package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteOrigins(t *testing.T) {
	handler := protectWrites(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }), nil)
	for _, tc := range []struct {
		header, value string
		want          int
	}{
		{"Origin", "https://share.example", 204},
		{"Origin", "https://other.example", 403},
		{"Origin", "null", 403},
		{"Referer", "https://other.example/page", 403},
		{"Sec-Fetch-Site", "same-site", 403},
		{"", "", 204},
	} {
		r := httptest.NewRequest("POST", "https://share.example/", nil)
		if tc.header != "" {
			r.Header.Set(tc.header, tc.value)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %q: got %d, want %d", tc.header, tc.value, w.Code, tc.want)
		}
	}
}

func TestWorkLimit(t *testing.T) {
	slots := make(chan struct{}, 1)
	handler := limitWork(slots, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	slots <- struct{}{}
	for _, want := range []int{503, 204, 204} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/zip", nil))
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
		if want == 503 {
			<-slots
		}
	}
}

func TestProxyWrites(t *testing.T) {
	for _, tc := range []struct {
		name, host, source, site, public string
		want                             int
	}{
		{"TLS termination", "share.example", "https://share.example", "same-origin", "", 204},
		{"direct HTTP", "share.example", "http://share.example", "", "", 204},
		{"different port", "share.example", "https://share.example:8443", "same-origin", "", 403},
		{"different host", "share.example", "https://other.example", "same-origin", "", 403},
		{"forwarded header alone", "share.example", "https://share.example", "", "", 403},
		{"rewritten host", "backend:9090", "https://share.example:8443", "", "https://share.example:8443", 204},
		{"public origin enforced", "backend:9090", "http://backend:9090", "", "https://share.example", 403},
		{"cross site", "share.example", "https://share.example", "cross-site", "https://share.example", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://"+tc.host+"/", nil)
			r.Header.Set("Origin", tc.source)
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("Sec-Fetch-Site", tc.site)
			w := httptest.NewRecorder()
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
			public, err := parsePublicOrigin(tc.public)
			if err != nil {
				t.Fatal(err)
			}
			protectWrites(next, public).ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Errorf("got %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestInvalidPublicOrigin(t *testing.T) {
	for _, value := range []string{"example.org", "https://", "ftp://example.org", "https://example.org/path", "https://user@example.org", "https://example.org?x", "https://example.org#x"} {
		if _, err := parsePublicOrigin(value); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
}
