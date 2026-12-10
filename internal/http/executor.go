package http

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gianlucarea/parley/internal/collection"
	"github.com/gianlucarea/parley/internal/env"
)

// AssertionResult holds the outcome of a single response assertion.
type AssertionResult struct {
	Name string
	Pass bool
	Got  string
	Want string
}

// Response holds the result of an executed HTTP request.
type Response struct {
	StatusCode int
	Status     string
	Headers    map[string]string
	Body       string
	Elapsed    time.Duration
	Assertions []AssertionResult
}

// ResolvedRequest is a request with every {{VAR}} placeholder substituted and
// auth folded into the headers: exactly what goes on the wire.
type ResolvedRequest struct {
	Method  string
	URL     string
	Body    string
	Headers http.Header
}

// Resolve substitutes vars into req and applies auth. It is shared by Execute
// and the curl exporter so both always describe the same request.
func Resolve(req collection.Request, vars map[string]string) (ResolvedRequest, error) {
	resolvedURL, err := env.Substitute(req.URL, vars)
	if err != nil {
		return ResolvedRequest{}, fmt.Errorf("url substitution: %w", err)
	}

	resolvedBody, err := env.Substitute(req.Body, vars)
	if err != nil {
		return ResolvedRequest{}, fmt.Errorf("body substitution: %w", err)
	}

	method := strings.ToUpper(req.Method)
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
		// valid
	default:
		return ResolvedRequest{}, fmt.Errorf("unsupported method: %s", req.Method)
	}

	// http.Header canonicalizes keys, so an auth-set Authorization overrides a
	// user-set one regardless of casing.
	headers := make(http.Header, len(req.Headers))
	for k, v := range req.Headers {
		resolved, err := env.Substitute(v, vars)
		if err != nil {
			return ResolvedRequest{}, fmt.Errorf("header %q substitution: %w", k, err)
		}
		headers.Set(k, resolved)
	}

	// Auth fields also support {{VAR}} substitution.
	if err := applyAuth(headers, req.Auth, vars); err != nil {
		return ResolvedRequest{}, fmt.Errorf("auth: %w", err)
	}

	return ResolvedRequest{Method: method, URL: resolvedURL, Body: resolvedBody, Headers: headers}, nil
}

// DefaultTimeout applies when a request doesn't set its own. Without it a
// hung server would freeze the TUI request forever.
const DefaultTimeout = 30 * time.Second

// Execute performs the HTTP request described by req, substituting any
// {{VAR}} placeholders using vars. Supported methods: GET, POST, PUT,
// PATCH, DELETE.
func Execute(req collection.Request, vars map[string]string) (Response, error) {
	resolved, err := Resolve(req, vars)
	if err != nil {
		return Response{}, err
	}

	var bodyReader io.Reader
	if resolved.Body != "" {
		bodyReader = strings.NewReader(resolved.Body)
	}

	httpReq, err := http.NewRequest(resolved.Method, resolved.URL, bodyReader)
	if err != nil {
		return Response{}, fmt.Errorf("building request: %w", err)
	}
	httpReq.Header = resolved.Headers

	if req.Timeout < 0 {
		return Response{}, fmt.Errorf("invalid timeout: %d (must be >= 0)", req.Timeout)
	}
	timeout := DefaultTimeout
	if req.Timeout > 0 {
		timeout = time.Duration(req.Timeout) * time.Second
	}
	client := &http.Client{Timeout: timeout}
	start := time.Now()
	resp, err := client.Do(httpReq)
	elapsed := time.Since(start)
	if err != nil {
		return Response{}, fmt.Errorf("executing request: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return Response{}, fmt.Errorf("reading response body: %w", err)
	}

	headers := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		headers[k] = strings.Join(vals, ", ")
	}

	result := Response{
		StatusCode: resp.StatusCode,
		Status:     resp.Status,
		Headers:    headers,
		Body:       string(rawBody),
		Elapsed:    elapsed,
	}
	runAssertions(req, &result)
	return result, nil
}

// runAssertions evaluates any expect declarations on req against the response.
func runAssertions(req collection.Request, resp *Response) {
	if req.Expect.Status != 0 {
		pass := resp.StatusCode == req.Expect.Status
		resp.Assertions = append(resp.Assertions, AssertionResult{
			Name: fmt.Sprintf("status == %d", req.Expect.Status),
			Pass: pass,
			Got:  fmt.Sprintf("%d", resp.StatusCode),
			Want: fmt.Sprintf("%d", req.Expect.Status),
		})
	}
	for _, s := range req.Expect.BodyContains {
		pass := strings.Contains(resp.Body, s)
		ar := AssertionResult{
			Name: fmt.Sprintf("body contains %q", s),
			Pass: pass,
			Want: "present",
		}
		if pass {
			ar.Got = "present"
		} else {
			ar.Got = "not found"
		}
		resp.Assertions = append(resp.Assertions, ar)
	}
}

// applyAuth sets the Authorization header based on the auth configuration.
func applyAuth(h http.Header, auth collection.Auth, vars map[string]string) error {
	switch strings.ToLower(auth.Type) {
	case "bearer":
		token, err := env.Substitute(auth.Token, vars)
		if err != nil {
			return err
		}
		h.Set("Authorization", "Bearer "+token)
	case "basic":
		username, err := env.Substitute(auth.Username, vars)
		if err != nil {
			return err
		}
		password, err := env.Substitute(auth.Password, vars)
		if err != nil {
			return err
		}
		encoded := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		h.Set("Authorization", "Basic "+encoded)
	case "":
		// no auth
	default:
		return fmt.Errorf("unsupported auth type: %s", auth.Type)
	}
	return nil
}
