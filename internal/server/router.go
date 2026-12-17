package server

import (
	"embed"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/wanetty/upgopher/internal/handlers"
	"github.com/wanetty/upgopher/internal/security"
	"github.com/wanetty/upgopher/internal/statics"
	"github.com/wanetty/upgopher/internal/transfers"
)

type Options struct {
	PublicOrigin             string
	Encrypted, Drop, History bool
	Single, Conflict         string
	Once                     func()
	TTL                      time.Duration
	URLs                     []string
}

// SetupRoutes initializes all HTTP routes with optional authentication
func SetupRoutes(
	dir string,
	user string,
	pass string,
	quiet bool,
	disableHiddenFiles bool,
	readOnly bool,
	maxTabs int,
	maxUploadSize int64,
	showHiddenFiles *bool,
	customPaths *map[string]string,
	customPathsMutex *sync.RWMutex,
	faviconFS *embed.FS,
	logoFS *embed.FS,
	opts Options,
) (func(), error) {
	public, err := parsePublicOrigin(opts.PublicOrigin)
	if err != nil {
		return func() {}, err
	}
	mux := http.NewServeMux()
	registerRoute := func(pattern string, h http.Handler) { mux.Handle(pattern, h) }
	fileHandlers := handlers.NewFileHandlers(dir, quiet, disableHiddenFiles, readOnly, maxUploadSize, showHiddenFiles, customPaths, customPathsMutex)
	fileHandlers.EncryptTransfers = opts.Encrypted
	fileHandlers.Conflict = opts.Conflict
	clipboardHandler := handlers.NewClipboardHandler(quiet, maxTabs)
	customPathHandler := handlers.NewCustomPathHandler(dir, quiet, customPaths, customPathsMutex)
	customPathHandler.DisableHiddenFiles = disableHiddenFiles
	uiHandlers := handlers.NewUIHandlers(quiet, disableHiddenFiles, readOnly, showHiddenFiles, faviconFS, logoFS)

	registerRoute("/connect", connection(opts.URLs))
	links := handlers.NewLinks()
	if opts.Single != "" {
		registerRoute("/", handlers.Single(opts.Single, opts.Once))
	} else if opts.Drop {
		registerRoute("/", fileHandlers.Drop())
	} else {
		registerRoute("/api/v1/manage", fileHandlers.Manage(links))
		registerRoute("/share/", links)
		clipboardHandler.History = opts.History
		clipboardHandler.TTL = opts.TTL
		registerRoute("/", fileHandlers.List())
		registerRoute("/download/", http.StripPrefix("/download/", fileHandlers.Download()))
		registerRoute("/delete/", http.StripPrefix("/delete/", fileHandlers.Delete()))
		registerRoute("/raw/", http.StripPrefix("/raw/", fileHandlers.Raw()))
		slots := make(chan struct{}, 4)
		registerRoute("/zip", limitWork(slots, fileHandlers.Zip()))
		registerRoute("/zip-selected", limitWork(slots, fileHandlers.ZipSelected()))
		registerRoute("/file-content", fileHandlers.FileContent())
		registerRoute("/search-file", limitWork(slots, fileHandlers.Search()))
		registerRoute("/api/v1/breadcrumbs", fileHandlers.Breadcrumbs())
		registerRoute("/api/v1/tree", fileHandlers.Tree())
		registerRoute("/clipboard/tabs", clipboardHandler.ListTabs())
		registerRoute("/clipboard/stream", clipboardHandler.ClipboardStream())
		registerRoute("/api/v1/screenshots/image", clipboardHandler.ScreenshotImage())
		registerRoute("/api/v1/screenshots", clipboardHandler.Screenshots())
		registerRoute("/screenshot/", http.StripPrefix("/screenshot/", clipboardHandler.ServeScreenshotDirect()))
		registerRoute("/clipboard", clipboardHandler.Handle())
		registerRoute("/mkdir", fileHandlers.Mkdir())
		registerRoute("/custom-path", customPathHandler.Handle())
		registerRoute("/showhiddenfiles", uiHandlers.ToggleHiddenFiles())
		registerRoute("/favicon.ico", uiHandlers.Favicon())
		registerRoute("/static/logopher.webp", uiHandlers.Logo())
	}
	cleanup := func() {}
	var root http.Handler = mux
	if fileHandlers.EncryptTransfers {
		manager, err := transfers.New(mux, maxUploadSize)
		if err != nil {
			return cleanup, err
		}
		if !quiet {
			log.Printf("Transfer encryption enabled (passive observers only). Server fingerprint: %s", manager.Fingerprint())
		}
		root = manager.Guard(statics.TransferPage)
		cleanup = manager.Close
	}
	registerRouteOnDefault("/", protectWrites(root, public), user, pass)
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-tick.C:
				links.Purge(now)
				clipboardHandler.Expire(now)
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done); cleanup() }) }, nil
}

// registerRouteOnDefault wraps handler with authentication if credentials are provided
func registerRouteOnDefault(pattern string, handler http.Handler, user string, pass string) {
	if user != "" && pass != "" {
		http.Handle(pattern, security.ApplyBasicAuth(convertToHandlerFunc(handler), user, pass))
	} else {
		http.Handle(pattern, handler)
	}
}

// convertToHandlerFunc converts http.Handler to http.HandlerFunc
func convertToHandlerFunc(h http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
	}
}

// Browser writes must come from this origin. CLI clients can omit browser headers.
func protectWrites(next http.Handler, public *url.URL) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			site := r.Header.Get("Sec-Fetch-Site")
			origin := r.Header.Get("Origin")
			if origin == "" {
				origin = r.Referer()
			}
			if (site != "" && site != "same-origin" && site != "none") || (origin != "" && !sameOrigin(r, origin, public)) {
				http.Error(w, "Cross-origin request denied", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func parsePublicOrigin(value string) (*url.URL, error) {
	if value == "" {
		return nil, nil
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || strings.ContainsAny(value, "?#") || strings.HasSuffix(u.Host, ":") {
		return nil, errors.New("UPGOPHER_PUBLIC_ORIGIN must be an HTTP or HTTPS origin without a path, credentials, query or fragment")
	}
	return u, nil
}

func sameOrigin(r *http.Request, source string, public *url.URL) bool {
	u, err := url.Parse(source)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	if public != nil {
		return u.Scheme == public.Scheme && strings.EqualFold(u.Host, public.Host)
	}
	if !strings.EqualFold(u.Host, r.Host) {
		return false
	}
	if r.TLS != nil {
		return u.Scheme == "https"
	}
	// A browser can attest to the public scheme across a TLS terminator.
	// Forwarded headers alone do not identify a trusted proxy.
	return u.Scheme == "http" || (u.Scheme == "https" && r.Header.Get("Sec-Fetch-Site") == "same-origin")
}

// Share a single concurrency budget across archive creation and file searches.
func limitWork(slots chan struct{}, next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		default:
			w.Header().Set("Retry-After", "5")
			http.Error(w, "Server busy", http.StatusServiceUnavailable)
		}
	}
}
