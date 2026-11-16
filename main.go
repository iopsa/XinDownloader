package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var (
	jm            = newJobManager()
	apiLimiter    = newRateLimiter(time.Minute, 15, "Too many requests from this IP, please try again after a minute.")
	statusLimiter = newRateLimiter(time.Minute, 150, "Too many status checks from this IP, please slow down.")
	thumbLimiter  = newRateLimiter(time.Minute, 60, "Too many thumbnail requests from this IP, please slow down.")
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
		log.Fatalf("cannot create downloads dir: %v", err)
	}
	go cleanupLoop()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/info", apiLimiter.middleware(handleInfo))
	mux.HandleFunc("POST /api/download", apiLimiter.middleware(handleDownload))
	mux.HandleFunc("GET /api/status/{jobID}", statusLimiter.middleware(handleStatus))
	mux.HandleFunc("GET /api/thumb", thumbLimiter.middleware(handleThumb))
	mux.Handle("GET /downloads/", http.StripPrefix("/downloads/", http.FileServer(http.Dir(downloadsDir))))
	mux.Handle("GET /", http.FileServer(http.Dir(publicDir)))

	handler := securityHeaders(mux)
	log.Printf("XinDownloader server running at http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, handler))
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
