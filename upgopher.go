package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"github.com/wanetty/upgopher/internal/security"
	"log"
	"math"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/wanetty/upgopher/internal/server"
)

//go:embed static/favicon.ico
var favicon embed.FS

//go:embed static/logopher.webp
var logo embed.FS

var quiet bool = false
var version = "1.23.2"
var showHiddenFiles bool = false
var disableHiddenFiles bool = false
var readOnly bool = false

var customPaths = make(map[string]string) // map[originalPath]customPath
var customPathsMutex sync.RWMutex         // protects customPaths from concurrent access

func printUsage() {
	out := flag.CommandLine.Output()
	fmt.Fprintln(out, "Usage: upgopher [flags] [file]")
	fmt.Fprintln(out, "Use a file instead of -dir or -drop. Durations accept 10s, 30m or 1h30m.")
	groups := []struct {
		title string
		names []string
	}{
		{"Sharing modes", []string{"dir", "readonly", "drop", "disable-hidden-files", "once", "expire"}},
		{"Network and logging", []string{"bind", "port", "q"}},
		{"Authentication and encryption", []string{"user", "pass", "ssl", "cert", "key", "encrypt-transfers"}},
		{"Uploads", []string{"max-upload-size", "on-conflict"}},
		{"Shared clipboard", []string{"max-tabs", "clipboard-history", "clipboard-ttl"}},
		{"HTTP timeouts", []string{"read-header-timeout", "read-timeout", "write-timeout"}},
	}
	for _, group := range groups {
		fmt.Fprintf(out, "\n%s\n", group.title)
		for _, name := range group.names {
			f := flag.Lookup(name)
			kind, description := flag.UnquoteUsage(f)
			label := "-" + name
			if kind != "" {
				label += " " + kind
			}
			switch f.DefValue {
			case "", "false", "0", "0s":
			default:
				description += " (default " + f.DefValue + ")"
			}
			fmt.Fprintf(out, "  %-30s %s\n", label, description)
		}
	}
}

// main initializes the server configuration and starts listening.
func main() {
	// Sharing modes
	dir := flag.String("dir", "./uploads", "Share this directory")
	readOnlyarg := flag.Bool("readonly", false, "Allow browsing and downloads without file changes")
	drop := flag.Bool("drop", false, "Accept uploads only and keep both copies on conflicts")
	disableHiddenFilesarg := flag.Bool("disable-hidden-files", false, "Hide dotfiles and disable the visibility toggle")
	once := flag.Bool("once", false, "Stop after one complete single-file download (incompatible with -encrypt-transfers)")
	expire := flag.Duration("expire", 0, "Stop accepting connections after this duration (0 disables expiry)")

	// Network and logging
	bind := flag.String("bind", "0.0.0.0", "Listen on this IP address")
	port := flag.Int("port", 9090, "Listen on this port (443 with -ssl unless explicitly set)")
	quietarg := flag.Bool("q", false, "Suppress routine logs and the terminal QR code")

	// Authentication and encryption
	user := flag.String("user", "", "Basic Auth username (requires -pass)")
	pass := flag.String("pass", "", "Basic Auth password (requires -user)")
	useTLS := flag.Bool("ssl", false, "Enable HTTPS with a self-signed certificate unless both -cert and -key are set")
	certFile := flag.String("cert", "", "Path to the HTTPS certificate")
	keyFile := flag.String("key", "", "Path to the HTTPS private key")
	encryptTransfers := flag.Bool("encrypt-transfers", false, "Encrypt file content in the browser (HTTPS or localhost, passive observers only)")

	// Uploads
	maxUploadSizeGB := flag.Int64("max-upload-size", 0, "Limit each upload request in GiB (0 means unlimited)")
	conflict := flag.String("on-conflict", "", "Choose rename, skip or overwrite (unset lets the browser ask and legacy clients overwrite)")

	// Shared clipboard
	maxTabs := flag.Int("max-tabs", 10, "Maximum number of clipboard tabs")
	history := flag.Bool("clipboard-history", false, "Keep the ten most recent previous text entries per tab")
	ttl := flag.Duration("clipboard-ttl", 0, "Clear text and history after this duration since the last write (0 disables expiry)")

	// HTTP timeouts
	readHeaderTimeout := flag.Duration("read-header-timeout", 10*time.Second, "Time allowed to read request headers")
	readTimeout := flag.Duration("read-timeout", 30*time.Minute, "Time allowed to read the entire request, including uploads (0 means unlimited)")
	writeTimeout := flag.Duration("write-timeout", 30*time.Minute, "Time allowed to write the response, including downloads (0 means unlimited)")

	flag.Usage = printUsage
	flag.Parse()
	// The standard parser stops at the first positional argument.
	// Accept flags on both sides of the file, preserving previously set flags.
	single := flag.Arg(0)
	if flag.NArg() > 1 {
		flag.CommandLine.Parse(flag.Args()[1:])
		if flag.NArg() != 0 {
			log.Fatal("Expected at most one file")
		}
	}
	if *expire < 0 || *ttl < 0 || net.ParseIP(*bind) == nil || *port < 1 || *port > 65535 {
		log.Fatal("Invalid duration, address or port")
	}
	if *conflict != "" && *conflict != "rename" && *conflict != "skip" && *conflict != "overwrite" {
		log.Fatal("Invalid conflict policy")
	}
	if single != "" && (isFlagPassed("dir") || *drop) {
		log.Fatal("A single file cannot be combined with -dir or -drop")
	}
	if *drop && (*readOnlyarg || (*conflict != "" && *conflict != "rename")) {
		log.Fatal("Use -drop with a writable directory and rename policy")
	}
	if *once && (single == "" || *encryptTransfers) {
		log.Fatal("Use -once with one file and without -encrypt-transfers")
	}
	var stopOnce func()
	if single != "" {
		path := filepath.Clean(single)
		*dir = filepath.Dir(path)
		if ok, err := security.IsSafePath(*dir, path); !ok || err != nil {
			log.Fatal("Invalid path")
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			log.Fatal("Expected a regular file")
		}
		*readOnlyarg = true
		if *once {
			stopOnce = func() { shutdownOnce.Do(func() { close(stopRequested) }) }
		}
	}
	if *drop {
		*conflict = "rename"
	}
	if !isFlagPassed("port") && *useTLS {
		*port = 443
	}
	urls := server.Addresses(*bind, fmt.Sprint(*port), *useTLS)

	quiet = *quietarg
	readOnly = *readOnlyarg

	if *maxUploadSizeGB < 0 {
		log.Fatalf("max-upload-size must be >= 0")
	}

	const oneGiB int64 = 1024 * 1024 * 1024
	var maxUploadSizeBytes int64
	if *maxUploadSizeGB > 0 {
		if *maxUploadSizeGB > math.MaxInt64/oneGiB {
			log.Fatalf("max-upload-size is too large")
		}
		maxUploadSizeBytes = *maxUploadSizeGB * oneGiB
	}

	if !quiet {
		log.Printf("Executing version %s", version)
		if readOnly {
			log.Printf("Running in READONLY mode - uploads and deletions are disabled")
		}
	}

	if err := os.MkdirAll(*dir, 0755); err != nil {
		log.Fatal("Cannot open sharing directory")
	}

	if (*user != "" && *pass == "") || (*user == "" && *pass != "") {
		log.Fatalf("If you use the username or password you have to use both.")
		return
	}
	if *disableHiddenFilesarg {
		disableHiddenFiles = true
	}

	// Setup all routes using centralized router
	cleanupTransfers, err := server.SetupRoutes(
		*dir,
		*user,
		*pass,
		quiet,
		disableHiddenFiles,
		readOnly,
		*maxTabs,
		maxUploadSizeBytes,
		&showHiddenFiles,
		&customPaths,
		&customPathsMutex,
		&favicon,
		&logo,
		server.Options{PublicOrigin: os.Getenv("UPGOPHER_PUBLIC_ORIGIN"), Encrypted: *encryptTransfers, Drop: *drop, Single: single, Once: stopOnce, URLs: urls, Conflict: *conflict, History: *history, TTL: *ttl},
	)
	if err != nil {
		log.Fatalf("Failed to initialize server: %v", err)
	}
	defer cleanupTransfers()

	addr := net.JoinHostPort(*bind, fmt.Sprint(*port))
	if !quiet {
		for _, u := range urls {
			log.Print(u)
		}
		fmt.Fprint(os.Stderr, server.TerminalQR(urls[0]))
	}
	if *expire > 0 {
		timer := time.AfterFunc(*expire, func() { shutdownOnce.Do(func() { close(stopRequested) }) })
		defer timer.Stop()
	}
	err = startServer(addr, *useTLS, *certFile, *keyFile, *readTimeout, *readHeaderTimeout, *writeTimeout)
	cleanupTransfers()
	if err != nil {
		log.Fatalf("Server stopped: %v", err)
	}
}

func startServer(addr string, useTLS bool, certFile, keyFile string, readTimeout time.Duration, readHeaderTimeout time.Duration, writeTimeout time.Duration) error {
	if useTLS {
		var cert tls.Certificate
		var err error

		if certFile != "" && keyFile != "" {
			cert, err = tls.LoadX509KeyPair(certFile, keyFile)
			if err != nil {
				return fmt.Errorf("load certificate and key pair: %w", err)
			}
		} else {
			if !quiet {
				log.Println("Generating a self-signed certificate.")
			}
			certPEM, keyPEM, err := generateSelfSignedCert()
			if err != nil {
				return fmt.Errorf("generate certificate: %w", err)
			}

			cert, err = tls.X509KeyPair(certPEM, keyPEM)
			if err != nil {
				return fmt.Errorf("create certificate key pair: %w", err)
			}
		}

		server := &http.Server{
			Addr: addr,
			TLSConfig: &tls.Config{
				Certificates: []tls.Certificate{cert},
			},
			ReadTimeout:       readTimeout,
			ReadHeaderTimeout: readHeaderTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       120 * time.Second,
		}

		if !quiet {
			log.Printf("[%s] Starting HTTPS server on %s", time.Now().Format("2006-01-02 15:04:05"), addr)
		}
		return serveUntilSignal(server, true)
	} else {
		server := &http.Server{
			Addr:              addr,
			ReadTimeout:       readTimeout,
			ReadHeaderTimeout: readHeaderTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       120 * time.Second,
		}

		if !quiet {
			log.Printf("[%s] Starting HTTP server on %s", time.Now().Format("2006-01-02 15:04:05"), addr)
		}
		return serveUntilSignal(server, false)
	}
}

var stopRequested = make(chan struct{})
var shutdownOnce sync.Once

// serveUntilSignal lets encrypted staging files be cleaned on ordinary exit.
func serveUntilSignal(s *http.Server, useTLS bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-done:
			return
		case <-stopRequested:
		case <-ctx.Done():
		}
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.Shutdown(shutdown); err != nil {
			_ = s.Close()
		}
	}()
	var err error
	if useTLS {
		err = s.ListenAndServeTLS("", "")
	} else {
		err = s.ListenAndServe()
	}
	close(done)
	<-stopped
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func generateSelfSignedCert() ([]byte, []byte, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"Self-signed"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return nil, nil, err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	return certPEM, keyPEM, nil
}

func isFlagPassed(name string) bool {
	found := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}
