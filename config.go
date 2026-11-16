package main

import (
	"path/filepath"
	"time"
)

// Anti-abuse limits, kept identical to the original Node version.
const (
	maxResolution      = 1080  // cap offered/requested resolution (short side)
	maxFileSize        = "2G"  // hard cap on download size
	maxConcurrentPerIP = 2     // simultaneous downloads per IP
	dailyQuotaPerIP    = 30    // max downloads per IP per day
	bodyLimitBytes     = 10240 // express.json({ limit: '10kb' })
)

const (
	downloadTimeout = 10 * time.Minute // force kill after 10 min
	jobTTL          = 10 * time.Minute // remove finished job from memory after 10 min
	fileRetention   = 5 * time.Minute  // delete result files older than 5 min
	cleanupInterval = 30 * time.Second // how often the file sweeper runs
)

var (
	publicDir    = filepath.Join(".", "public")
	downloadsDir = filepath.Join(publicDir, "downloads")
)
