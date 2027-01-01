package compose

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOneClickAnswers(t *testing.T) {
	for code, isOK := range map[int]bool{http.StatusOK: true, http.StatusAccepted: true, http.StatusFound: false, http.StatusNotFound: false} {
		calls := 0
		web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.Method != "POST" || r.FormValue("List-Unsubscribe") != "One-Click" {
				t.Error(r.Method, r.Form)
			}
			w.Header().Set("Location", "/other")
			w.WriteHeader(code)
		}))
		if err := oneClick(web.URL, true); (err == nil) != isOK || calls != 1 {
			t.Errorf("%d: %v after %d calls", code, err, calls)
		}
		web.Close()
	}
}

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
