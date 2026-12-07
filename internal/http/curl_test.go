package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gianlucarea/parley/internal/collection"
)

func TestBuildCurl(t *testing.T) {
	tests := []struct {
		name string
		req  collection.Request
		vars map[string]string
		want string
	}{
		{
			name: "plain GET omits -X",
			req:  collection.Request{Method: "get", URL: "https://api.test/users"},
			want: `curl 'https://api.test/users'`,
		},
		{
			name: "POST with quotes and newline in body",
			req: collection.Request{
				Method:  "POST",
				URL:     "https://api.test/items",
				Headers: map[string]string{"Content-Type": "application/json"},
				Body:    "{\"name\": \"it's\"}\n",
			},
			want: "curl -X POST 'https://api.test/items' -H 'Content-Type: application/json' --data-raw '{\"name\": \"it'\\''s\"}\n'",
		},
		{
			name: "body starting with @ uses --data-raw, suppresses curl's default Content-Type",
			req:  collection.Request{Method: "POST", URL: "https://api.test/", Body: "@foo"},
			want: `curl -X POST 'https://api.test/' -H 'Content-Type:' --data-raw '@foo'`,
		},
		{
			name: "GET with body keeps -X GET",
			req:  collection.Request{Method: "GET", URL: "https://api.test/", Body: "x", Headers: map[string]string{"Content-Type": "text/plain"}},
			want: `curl -X GET 'https://api.test/' -H 'Content-Type: text/plain' --data-raw 'x'`,
		},
		{
			name: "bearer auth with vars",
			req: collection.Request{
				Method: "GET",
				URL:    "{{BASE}}/me",
				Auth:   collection.Auth{Type: "bearer", Token: "{{TOKEN}}"},
			},
			vars: map[string]string{"BASE": "https://api.test", "TOKEN": "abc"},
			want: `curl 'https://api.test/me' -H 'Authorization: Bearer abc'`,
		},
		{
			name: "basic auth",
			req: collection.Request{
				Method: "GET",
				URL:    "https://api.test/",
				Auth:   collection.Auth{Type: "basic", Username: "u", Password: "p"},
			},
			want: `curl 'https://api.test/' -H 'Authorization: Basic dTpw'`,
		},
		{
			name: "auth overrides user Authorization header, headers sorted",
			req: collection.Request{
				Method:  "GET",
				URL:     "https://api.test/",
				Headers: map[string]string{"authorization": "old", "X-B": "2", "X-A": "1"},
				Auth:    collection.Auth{Type: "bearer", Token: "new"},
			},
			want: `curl 'https://api.test/' -H 'Authorization: Bearer new' -H 'X-A: 1' -H 'X-B: 2'`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Resolve(tt.req, tt.vars)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if got := BuildCurl(r); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestResolve_Errors(t *testing.T) {
	if _, err := Resolve(collection.Request{Method: "TRACE", URL: "http://x"}, nil); err == nil {
		t.Error("expected unsupported method error")
	}
	if _, err := Resolve(collection.Request{Method: "GET", URL: "{{MISSING}}"}, nil); err == nil {
		t.Error("expected unresolved variable error")
	}
	if _, err := Resolve(collection.Request{Method: "GET", URL: "http://x", Auth: collection.Auth{Type: "digest"}}, nil); err == nil {
		t.Error("expected unsupported auth error")
	}
}

// Resolve must describe exactly what Execute sends.
func TestResolve_MatchesExecute(t *testing.T) {
	tests := []struct {
		name string
		req  collection.Request
	}{
		{"with content-type", collection.Request{
			Method:  "put",
			Headers: map[string]string{"Content-Type": "text/plain", "X-Custom": "1"},
			Body:    "hello",
			Auth:    collection.Auth{Type: "bearer", Token: "t"},
		}},
		{"body without content-type", collection.Request{Method: "POST", Body: "raw"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotMethod, gotBody string
			var gotHeader http.Header
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotHeader = r.Method, r.Header.Clone()
				b, _ := io.ReadAll(r.Body)
				gotBody = string(b)
			}))
			defer srv.Close()

			req := tt.req
			req.URL = srv.URL + "/x"
			r, err := Resolve(req, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Execute(req, nil); err != nil {
				t.Fatal(err)
			}
			if gotMethod != r.Method || gotBody != r.Body {
				t.Errorf("Execute sent %s %q, Resolve says %s %q", gotMethod, gotBody, r.Method, r.Body)
			}
			// The server also sees transport headers (User-Agent, ...), so check
			// every resolved header arrived and no Content-Type was invented.
			for k := range r.Headers {
				if gotHeader.Get(k) != r.Headers.Get(k) {
					t.Errorf("header %s: Execute sent %q, Resolve says %q", k, gotHeader.Get(k), r.Headers.Get(k))
				}
			}
			if r.Headers.Get("Content-Type") == "" && gotHeader.Get("Content-Type") != "" {
				t.Errorf("Execute sent unexpected Content-Type %q", gotHeader.Get("Content-Type"))
			}
		})
	}
}
