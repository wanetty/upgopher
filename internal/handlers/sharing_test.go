package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestManageAndShare(t *testing.T) {
	dir := t.TempDir()
	fh := &FileHandlers{Dir: dir, Quiet: true}
	links := NewLinks()
	manage := fh.Manage(links)
	call := func(action, src, dst string, want int) string {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"action": action, "path": base64.StdEncoding.EncodeToString([]byte(src)), "destination": base64.StdEncoding.EncodeToString([]byte(dst)), "minutes": 1, "limit": 1})
		r := httptest.NewRequest("POST", "/api/v1/manage", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		manage(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	call("copy", "a", "b", 200)
	call("move", "b", "a", 409)
	call("move", "b", "c", 200)
	call("copy", "a", "../outside", 403)
	call("info", "../outside", "", 403)
	fh.ReadOnly = true
	call("move", "a", "x", 403)
	if !strings.Contains(call("hash", "c", "", 200), "ba7816bf8f01cfea414140de5dae2223") {
		t.Fatal("wrong hash")
	}
	var link struct{ URL string }
	if err := json.Unmarshal([]byte(call("share", "a", "", 200)), &link); err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			links.ServeHTTP(w, httptest.NewRequest("GET", link.URL, nil))
			if w.Code == 200 && w.Body.String() == "abc" {
				count.Add(1)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal(count.Load())
	}
	call("share", "a", "", 200)
	links.Purge(time.Now().Add(2 * time.Minute))
	if len(links.items) != 0 {
		t.Fatal("expired links retained")
	}
}

func TestUploadPolicies(t *testing.T) {
	dir := t.TempDir()
	fh := &FileHandlers{Dir: dir}
	dst := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(dst, []byte("initial"), 0600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tmp := filepath.Join(dir, fmt.Sprint(i))
			if err := os.WriteFile(tmp, []byte("copy"), 0600); err != nil {
				t.Error(err)
				return
			}
			if ok, err := fh.publish(tmp, dst, "rename"); !ok || err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 7 {
		t.Fatal(files, err)
	}
	if ok, err := fh.publish("", dst, "skip"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := fh.publish("", dst, "ask"); !os.IsExist(err) {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	fh.streamZip(w, dir, []string{dir})
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(z.File) != 7 {
		t.Fatal(err)
	}
}

func TestRestrictedModes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	single := Single(path, func() { calls++ })
	drop := (&FileHandlers{Dir: dir, Conflict: "rename"}).Drop()
	for _, handler := range []http.HandlerFunc{single, drop} {
		for _, path := range []string{"/clipboard", "/zip", "/api/v1/tree", "/download/"} {
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest("GET", path, nil))
			if w.Code != 404 {
				t.Error(path, w.Code)
			}
		}
	}
	for _, want := range []int{200, 409} {
		w := httptest.NewRecorder()
		single(w, httptest.NewRequest("GET", "/receive", nil))
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestClipboardHistoryExpiry(t *testing.T) {
	ch := NewClipboardHandler(true, 3)
	ch.History = true
	ch.TTL = time.Minute
	for i := 0; i < 12; i++ {
		r := httptest.NewRequest("POST", "/clipboard", strings.NewReader(fmt.Sprint(i)))
		r.RemoteAddr = "192.0.2.198:1000"
		w := httptest.NewRecorder()
		ch.Handle()(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	history := func() string {
		w := httptest.NewRecorder()
		ch.Handle()(w, httptest.NewRequest("GET", "/clipboard?history=1", nil))
		return strings.TrimSpace(w.Body.String())
	}
	if history() != `["10","9","8","7","6","5","4","3","2","1"]` {
		t.Fatal(history())
	}
	ch.Expire(time.Now().Add(2 * time.Minute))
	if history() != "[]" || ch.store.tabs["default"].Content != "" {
		t.Fatal("text retained")
	}
}

type interruptedResponse struct{ *httptest.ResponseRecorder }

func (interruptedResponse) Write([]byte) (int, error) { return 0, http.ErrAbortHandler }

func TestInterruptedSingleDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.bin")
	if err := os.WriteFile(path, make([]byte, 8<<20), 0600); err != nil {
		t.Fatal(err)
	}
	completed := false
	handler := Single(path, func() { completed = true })
	handler(interruptedResponse{httptest.NewRecorder()}, httptest.NewRequest("GET", "/receive", nil))
	if completed {
		t.Fatal("interrupted write counted as completed")
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/receive", nil))
	if !completed || w.Body.Len() != 8<<20 {
		t.Fatal("download unavailable after interruption")
	}
}
