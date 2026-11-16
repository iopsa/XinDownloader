package app

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	jm            = newJobManager()
	apiLimiter    = newRateLimiter(time.Minute, 15, "Too many requests from this IP, please try again after a minute.")
	statusLimiter = newRateLimiter(time.Minute, 150, "Too many status checks from this IP, please slow down.")
	thumbLimiter  = newRateLimiter(time.Minute, 60, "Too many thumbnail requests from this IP, please slow down.")
)

// Run starts the XinDownloader HTTP server and blocks until it stops.
func Run() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
		return fmt.Errorf("cannot create downloads dir: %w", err)
	}
	go cleanupLoop()

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           newHandler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("XinDownloader server running at http://localhost:%s", port)
	return srv.ListenAndServe()
}

// newHandler wires every route and wraps them with the security headers.
func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/info", apiLimiter.middleware(handleInfo))
	mux.HandleFunc("POST /api/download", apiLimiter.middleware(handleDownload))
	mux.HandleFunc("GET /api/status/{jobID}", statusLimiter.middleware(handleStatus))
	mux.HandleFunc("GET /api/thumb", thumbLimiter.middleware(handleThumb))

	// Download files are served without a directory index (the old Express
	// setup never listed the folder either).
	downloadsServer := http.FileServer(http.Dir(downloadsDir))
	mux.Handle("GET /downloads/", http.StripPrefix("/downloads/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		downloadsServer.ServeHTTP(w, r)
	})))
	mux.Handle("GET /", http.FileServer(http.Dir(publicDir)))

	return securityHeaders(mux)
}

// cleanupLoop deletes result files older than fileRetention every 30 seconds.
func cleanupLoop() {
	t := time.NewTicker(cleanupInterval)
	defer t.Stop()
	for range t.C {
		entries, err := os.ReadDir(downloadsDir)
		if err != nil {
			continue
		}
		cutoff := time.Now().Add(-fileRetention)
		for _, e := range entries {
			if e.Name() == ".keep" {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			if info.ModTime().Before(cutoff) {
				if err := os.Remove(filepath.Join(downloadsDir, e.Name())); err == nil {
					log.Printf("Deleted expired file: %s", e.Name())
				}
			}
		}
	}
}
