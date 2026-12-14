package main

import (
	_ "embed"
	"strings"
)

//go:embed ui/dist/index.html
var page string

const documentURL = "https://focusrelay.invalid/index.html"
const appHeaders = "Content-Type: text/html; charset=utf-8\r\nCache-Control: no-store\r\nX-Content-Type-Options: nosniff\r\nContent-Security-Policy: frame-ancestors 'none'\r\n"

func startupResource(uri, key string) ([]byte, int, string, string) {
	if uri != documentURL {
		return nil, 403, "Blocked", "Cache-Control: no-store\r\n"
	}
	return []byte(strings.Replace(page, "__SESSION_KEY__", key, 1)), 200, "OK", appHeaders
}
