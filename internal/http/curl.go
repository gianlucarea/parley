package http

import (
	"sort"
	"strings"
)

// BuildCurl renders r as a copy-pasteable curl command. Values are resolved,
// so the output contains any secrets the request uses.
func BuildCurl(r ResolvedRequest) string {
	var b strings.Builder
	b.WriteString("curl")
	// GET is curl's default; leaving -X out keeps the common case readable.
	if r.Method != "GET" {
		b.WriteString(" -X " + r.Method)
	}
	b.WriteString(" " + shellQuote(r.URL))

	// Sorted so the same request always yields the same command.
	keys := make([]string, 0, len(r.Headers))
	for k := range r.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range r.Headers[k] {
			b.WriteString(" -H " + shellQuote(k+": "+v))
		}
	}

	if r.Body != "" {
		b.WriteString(" -d " + shellQuote(r.Body))
	}
	return b.String()
}

// shellQuote wraps s in single quotes for POSIX shells; embedded single quotes
// are closed, escaped, and reopened.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
