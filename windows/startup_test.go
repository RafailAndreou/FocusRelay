package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
)

func TestEmbeddedDocument(t *testing.T) {
	b, n, _, h := startupResource(documentURL, "launch-key")
	if n != 200 || !strings.Contains(h, "text/html") || !bytes.Contains(b, []byte(`data-key="launch-key"`)) || bytes.Contains(b, []byte("__SESSION_KEY__")) {
		t.Fatal("invalid document route")
	}
	script := regexp.MustCompile("(?s)<script>(.*?)</script>").FindSubmatch(b)
	if len(script) != 2 {
		t.Fatal("missing inline JS")
	}
	digest := sha256.Sum256(script[1])
	if !bytes.Contains(b, []byte("sha256-"+base64.StdEncoding.EncodeToString(digest[:]))) {
		t.Fatal("CSP does not authorize shipped script")
	}
	for _, u := range []string{"about:blank", documentURL + "?other", "https://focusrelay.invalid/missing", "https://other.invalid/index.html"} {
		body, code, _, _ := startupResource(u, "launch-key")
		if code != 403 || len(body) != 0 {
			t.Fatal(u)
		}
	}
}
