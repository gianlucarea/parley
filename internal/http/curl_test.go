package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
			want: "curl -X POST 'https://api.test/items' -H 'Content-Type: application/json' -d '{\"name\": \"it'\\''s\"}\n'",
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
	var gotMethod, gotAuth, gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotAuth, gotCT = r.Method, r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
	}))
	defer srv.Close()

	req := collection.Request{
		Method:  "put",
		URL:     srv.URL + "/x",
		Headers: map[string]string{"Content-Type": "text/plain"},
		Body:    "hello",
		Auth:    collection.Auth{Type: "bearer", Token: "t"},
	}
	r, err := Resolve(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(req, nil); err != nil {
		t.Fatal(err)
	}
	if gotMethod != r.Method || gotAuth != r.Headers.Get("Authorization") ||
		gotCT != r.Headers.Get("Content-Type") || gotBody != r.Body {
		t.Errorf("Execute sent %s %q %q %q, Resolve says %+v", gotMethod, gotAuth, gotCT, gotBody, r)
	}
	if !strings.HasPrefix(BuildCurl(r), "curl -X PUT ") {
		t.Errorf("unexpected curl: %s", BuildCurl(r))
	}
}
