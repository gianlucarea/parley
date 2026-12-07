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
	// GET is curl's default, but -d switches curl to POST, so a GET with a
	// body needs the explicit -X.
	if r.Method != "GET" || r.Body != "" {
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
		// curl invents a form Content-Type when a body has none; Parley sends
		// none, so suppress it to keep the command faithful.
		if r.Headers.Get("Content-Type") == "" {
			b.WriteString(" -H 'Content-Type:'")
		}
		// --data-raw: plain -d treats a body starting with @ as a filename.
		b.WriteString(" --data-raw " + shellQuote(r.Body))
	}
	return b.String()
}

// shellQuote wraps s in single quotes for POSIX shells; embedded single quotes
// are closed, escaped, and reopened.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
