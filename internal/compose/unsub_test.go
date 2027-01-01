package compose

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOneClick(t *testing.T) {
	posts := 0
	web := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { posts++ }))
	defer web.Close()
	// The test certificate is not trusted, so the request must fail.
	if err := oneClick(web.URL, true); err == nil || posts != 0 {
		t.Fatal("an untrusted certificate must stop the request")
	}
	if err := oneClick(web.URL, false); err == nil || !strings.Contains(err.Error(), "public internet") {
		t.Fatal(err)
	}
}
