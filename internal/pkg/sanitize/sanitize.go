package sanitize

import (
	"html"
	"regexp"
	"strings"
)

var (
	scriptTagRe = regexp.MustCompile(`(?is)<\s*script[^>]*>.*?<\s*/\s*script\s*>`)
	htmlTagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	jsProtoRe   = regexp.MustCompile(`(?i)javascript\s*:`)
)

// CleanText strips dangerous HTML/script tags, javascript: URIs, and trims whitespace.
func CleanText(input string) string {
	s := strings.TrimSpace(input)
	s = scriptTagRe.ReplaceAllString(s, "")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = jsProtoRe.ReplaceAllString(s, "")
	return strings.TrimSpace(html.UnescapeString(s))
}

// HasXSSVector checks whether input contains obvious XSS patterns.
func HasXSSVector(input string) bool {
	lower := strings.ToLower(input)
	return strings.Contains(lower, "<script") ||
		strings.Contains(lower, "javascript:") ||
		strings.Contains(lower, "onerror=") ||
		strings.Contains(lower, "onload=")
}

// EscapeLikePattern escapes LIKE wildcards (\, %, _) so user search strings cannot trigger broad pattern scans.
func EscapeLikePattern(input string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(strings.TrimSpace(input))
}
