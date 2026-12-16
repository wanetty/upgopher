package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteOrigins(t *testing.T) {
	handler := protectWrites(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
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
