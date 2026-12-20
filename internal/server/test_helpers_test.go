package server

import "strings"

// funcBody returns the source slice from signature up to next (or the end of
// src when next is not found). Used by JS-wiring tests in the server package.
func funcBody(src, signature, next string) string {
	start := strings.Index(src, signature)
	if start < 0 {
		return ""
	}
	rest := src[start:]
	if end := strings.Index(rest, next); end > 0 {
		return rest[:end]
	}
	return rest
}
