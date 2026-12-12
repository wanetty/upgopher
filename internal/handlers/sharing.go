package handlers

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wanetty/upgopher/internal/security"
	"github.com/wanetty/upgopher/internal/statics"
)

// Check every existing component, including the final item, before using it.
func safeTarget(root, path string) bool {
	ok, err := security.IsSafePath(root, path)
	if !ok || err != nil {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		root = filepath.Join(root, part)
		info, err := os.Lstat(root)
		if os.IsNotExist(err) {
			return true
		}
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

func (fh *FileHandlers) target(encoded string) string {
	data, err := base64.StdEncoding.DecodeString(encoded)
	rel := filepath.Clean(string(data))
	if err != nil || rel == "." || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return ""
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == ".." || fh.DisableHiddenFiles && strings.HasPrefix(part, ".") {
			return ""
		}
	}
	p := filepath.Join(fh.Dir, rel)
	if !safeTarget(fh.Dir, p) {
		return ""
	}
	return p
}

type ticket struct {
	original   os.FileInfo
	root, path string
	expires    time.Time
	left       int
}
type Links struct {
	mu    sync.Mutex
	items map[string]*ticket
}

func NewLinks() *Links { return &Links{items: make(map[string]*ticket)} }
func (l *Links) Purge(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, t := range l.items {
		if !now.Before(t.expires) {
			delete(l.items, id)
		}
	}
}
func (l *Links) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/share/")
	l.mu.Lock()
	t := l.items[id]
	if t == nil || t.left <= 0 || !time.Now().Before(t.expires) || r.Method != "GET" {
		l.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	t.left--
	l.mu.Unlock()
	if !sendFile(w, r, t.root, t.path, t.original) {
		l.mu.Lock()
		t.left++
		l.mu.Unlock()
	}
}

func sendFile(w http.ResponseWriter, r *http.Request, root, path string, original os.FileInfo) bool {
	if !safeTarget(root, path) {
		http.NotFound(w, r)
		return false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return false
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || original != nil && (!os.SameFile(original, info) || original.Size() != info.Size() || !original.ModTime().Equal(info.ModTime())) {
		http.NotFound(w, r)
		return false
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	w.Header().Set("Content-Length", fmt.Sprint(info.Size()))
	_, err = io.CopyN(w, f, info.Size())
	return err == nil && r.Context().Err() == nil
}

const landing = `<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1"><title>Upgopher</title><style>body{font:18px system-ui;text-align:center;margin:15vh auto;color:#183346;overflow-wrap:anywhere;padding:1rem}a,button{display:inline-block;background:#126980;color:white;padding:.8rem;border:0;border-radius:.6rem;font:inherit;margin:1rem}input{max-width:100%}</style><h1>Upgopher</h1>`

func Single(path string, once func()) http.HandlerFunc {
	path = filepath.Clean(path)
	root := filepath.Dir(path)
	var mu sync.Mutex
	busy := false
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			http.Error(w, "GET only", 405)
			return
		}
		if r.URL.Path == "/" && safeTarget(root, path) {
			info, err := os.Stat(path)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, landing)
			fmt.Fprintf(w, `<p>%s · %d bytes</p><a href="/receive?path=%s">Download</a><a href="/connect">Connect device</a>`, html.EscapeString(info.Name()), info.Size(), url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(info.Name()))))
			return
		}
		if r.URL.Path != "/receive" {
			http.NotFound(w, r)
			return
		}
		if once == nil {
			sendFile(w, r, root, path, nil)
			return
		}
		mu.Lock()
		if busy {
			mu.Unlock()
			http.Error(w, "Unavailable", 409)
			return
		}
		busy = true
		mu.Unlock()
		if sendFile(w, r, root, path, nil) {
			once()
		} else {
			mu.Lock()
			busy = false
			mu.Unlock()
		}
	}
}

func (fh *FileHandlers) Drop() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		if r.Method == "POST" {
			fh.handlePostRequest(w, r, fh.Dir, "")
			return
		}
		if r.Method != "GET" {
			http.Error(w, "GET or POST only", 405)
			return
		}
		fmt.Fprint(w, landing+`<p>Send files</p><input type=file multiple id=files><button id=send>Upload</button><a href="/connect">Connect device</a><p id=status role=status></p>`)
		if fh.EncryptTransfers {
			statics.CryptoScript(w)
		}
		fmt.Fprint(w, `<script>
 const button=document.querySelector('#send'),input=document.querySelector('#files'),msg=document.querySelector('#status');
 button.onclick=async()=>{
 if(!input.files.length)return;
 button.disabled=true;
 try{
 for(const file of input.files){
 const data=new FormData();data.append('file',file);
 msg.textContent='Sending '+file.name;
 const res=await fetch('/',{method:'POST',headers:{Accept:'application/json'},body:data});
 if(!res.ok)throw Error('Upload failed: '+file.name);
 await res.json();
 }
 msg.textContent='Received '+input.files.length+' file(s)';input.value='';
 }catch(e){msg.textContent=e.message}finally{button.disabled=false}
 };
 </script>`)
	}
}

// Manage operates on base64 paths relative to the shared root.
func (fh *FileHandlers) Manage(links *Links) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action, Path, Destination string
			Minutes, Limit            int
		}
		if r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&req) != nil {
			http.Error(w, "Invalid request", 400)
			return
		}
		src := fh.target(req.Path)
		if src == "" {
			http.Error(w, "Invalid path", 403)
			return
		}
		info, err := os.Stat(src)
		if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
			http.NotFound(w, r)
			return
		}
		result := map[string]any{"name": info.Name(), "size": info.Size(), "modified": info.ModTime(), "folder": info.IsDir()}
		switch req.Action {
		case "info":
		case "hash":
			if info.IsDir() {
				http.Error(w, "Select a file", 400)
				return
			}
			f, err := os.Open(src)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			hash := sha256.New()
			if _, err = io.Copy(hash, f); err != nil {
				http.Error(w, "Read failed", 500)
				return
			}
			result["sha256"] = fmt.Sprintf("%x", hash.Sum(nil))
		case "share":
			if info.IsDir() || req.Minutes < 1 || req.Minutes > 10080 || req.Limit < 1 || req.Limit > 10000 {
				http.Error(w, "Select a file, 1–10080 minutes and 1–10000 downloads", 400)
				return
			}
			id, _, err := generateToken()
			if err != nil {
				http.Error(w, "Link unavailable", 500)
				return
			}
			links.mu.Lock()
			if len(links.items) >= 4096 {
				links.mu.Unlock()
				http.Error(w, "Too many links", 429)
				return
			}
			links.items[id] = &ticket{info, fh.Dir, src, time.Now().Add(time.Duration(req.Minutes) * time.Minute), req.Limit}
			links.mu.Unlock()
			result["url"] = "/share/" + id + "?path=" + url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(info.Name())))
		case "move", "copy":
			if fh.ReadOnly {
				http.Error(w, "Read only", 403)
				return
			}
			dst := fh.target(req.Destination)
			if dst == "" {
				http.Error(w, "Invalid destination", 403)
				return
			}
			fh.writeMu.Lock()
			defer fh.writeMu.Unlock()
			if _, err := os.Lstat(dst); !os.IsNotExist(err) {
				http.Error(w, "Destination already exists", 409)
				return
			}
			if req.Action == "move" {
				err = os.Rename(src, dst)
			} else {
				err = fh.copyTree(src, dst)
			}
			if err != nil {
				http.Error(w, "Operation failed. Check destination and permissions.", 409)
				return
			}
		default:
			http.Error(w, "Unknown action", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(result)
	}
}

func (fh *FileHandlers) copyTree(src, dst string) error {
	if inside, _ := security.IsSafePath(src, dst); inside {
		return fs.ErrInvalid
	}
	// Stage beside the destination so failed copies never publish a partial tree.
	stage, err := os.MkdirTemp(filepath.Dir(dst), ".copy-*")
	if err != nil {
		return err
	}
	if !safeTarget(fh.Dir, stage) {
		return fs.ErrInvalid
	}
	defer os.RemoveAll(stage)
	out := filepath.Join(stage, "item")
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == stage || !safeTarget(fh.Dir, path) || fh.DisableHiddenFiles && strings.HasPrefix(d.Name(), ".") {
			return fs.ErrInvalid
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(out, rel)
		if !safeTarget(fh.Dir, target) {
			return fs.ErrInvalid
		}
		if d.IsDir() {
			return os.Mkdir(target, 0755)
		}
		if !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, in)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
	if err != nil {
		return err
	}
	return os.Rename(out, dst)
}
