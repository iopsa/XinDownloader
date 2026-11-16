package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var (
	formatInputRe = regexp.MustCompile(`^[a-zA-Z0-9+]+$`)
	resInputRe    = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
	resNumRe      = regexp.MustCompile(`^(\d+)p?$`)
	resWHRe       = regexp.MustCompile(`(\d+)x(\d+)`)
	progressRe    = regexp.MustCompile(`\[download\]\s+(\d+\.\d+)%`)
	jobIDRe       = regexp.MustCompile(`^[a-zA-Z0-9]+$`)
)

// thumbClient proxies thumbnails; every redirect hop is re-validated so a
// public image URL cannot bounce the request onto an internal address.
var thumbClient = &http.Client{
	Timeout: 8 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if !isValidURL(req.URL.String()) {
			return errors.New("redirect target blocked")
		}
		return nil
	},
}

type formatOut struct {
	FormatID   string   `json:"format_id"`
	Ext        string   `json:"ext"`
	Resolution string   `json:"resolution"`
	Filesize   *float64 `json:"filesize"`
	Vcodec     string   `json:"vcodec"`
	Acodec     string   `json:"acodec"`
}

// ytFormat is the subset of yt-dlp -J output the picker needs.
type ytFormat struct {
	FormatID       string   `json:"format_id"`
	Ext            string   `json:"ext"`
	Resolution     string   `json:"resolution"`
	Filesize       *int64   `json:"filesize"`
	FilesizeApprox *float64 `json:"filesize_approx"`
	Vcodec         string   `json:"vcodec"`
	Acodec         string   `json:"acodec"`
	Width          *int     `json:"width"`
	Height         *int     `json:"height"`
	Tbr            *float64 `json:"tbr"`
}

type downloadRequest struct {
	URL         string `json:"url"`
	Format      string `json:"format"`
	Resolution  string `json:"resolution"`
	Orientation string `json:"orientation"`
}

type infoResponse struct {
	Title     string      `json:"title"`
	Duration  *float64    `json:"duration"`
	Thumbnail string      `json:"thumbnail"`
	Uploader  string      `json:"uploader"`
	Formats   []formatOut `json:"formats"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimitBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			// Empty body behaves like express.json: the handler sees an empty
			// object and its own validation answers.
			return true
		}
		if _, ok := err.(*http.MaxBytesError); ok {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Request body too large"})
			return false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
		return false
	}
	return true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func extOrDefault(ext string) string {
	if ext == "" {
		return "mp4"
	}
	return ext
}

// pickFormats reproduces the /api/info picker from index.js: skip audio-only,
// measure quality on the SHORTER side (480-1080), de-duplicate per resolution
// keeping the richest bitrate, preserve first-seen order.
func pickFormats(formats []ytFormat) []formatOut {
	var out []formatOut
	scores := make(map[string]float64)
	for _, f := range formats {
		if f.Vcodec == "" || f.Vcodec == "none" {
			continue
		}
		width, height := 0, 0
		if f.Width != nil {
			width = *f.Width
		}
		if f.Height != nil {
			height = *f.Height
		}
		if (width < 1 || height < 1) && f.Resolution != "" {
			if m := resWHRe.FindStringSubmatch(f.Resolution); m != nil {
				if width < 1 {
					width = atoi(m[1])
				}
				if height < 1 {
					height = atoi(m[2])
				}
			}
		}
		if width < 1 || height < 1 {
			continue
		}
		shortSide := width
		if height < shortSide {
			shortSide = height
		}
		if shortSide < 480 || shortSide > maxResolution {
			continue
		}
		resolution := f.Resolution
		if resolution == "" {
			resolution = fmt.Sprintf("%dx%d", width, height)
		}
		var score float64
		switch {
		case f.Filesize != nil:
			score = float64(*f.Filesize)
		case f.FilesizeApprox != nil:
			score = *f.FilesizeApprox
		case f.Tbr != nil:
			score = *f.Tbr
		}
		var sizeVal *float64
		switch {
		case f.Filesize != nil:
			v := float64(*f.Filesize)
			sizeVal = &v
		case f.FilesizeApprox != nil:
			v := *f.FilesizeApprox
			sizeVal = &v
		}
		candidate := formatOut{
			FormatID:   f.FormatID,
			Ext:        extOrDefault(f.Ext),
			Resolution: resolution,
			Filesize:   sizeVal,
			Vcodec:     f.Vcodec,
			Acodec:     f.Acodec,
		}
		found := false
		for i := range out {
			if out[i].Resolution == resolution {
				found = true
				if score > scores[resolution] {
					out[i] = candidate
					scores[resolution] = score
				}
				break
			}
		}
		if !found {
			out = append(out, candidate)
			scores[resolution] = score
		}
	}
	return out
}

// handleInfo scans a source URL with yt-dlp -J and returns the picker list.
func handleInfo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.URL == "" || !isValidURL(body.URL) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Valid external HTTP/HTTPS URL is required"})
		return
	}

	cmd := exec.Command("yt-dlp", "--js-runtimes", "node", "--retries", "5", "--socket-timeout", "30", "-J", "--no-playlist", "--max-filesize", maxFileSize, body.URL)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		log.Printf("yt-dlp info failed: %s", tail(stderr.String(), 400))
		msg := "Failed to retrieve video details. Make sure the URL is valid."
		if extracted := extractYtDlpError(stderr.String()); extracted != nil {
			msg = *extracted
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": msg})
		return
	}

	var data struct {
		Title      string   `json:"title"`
		Duration   *float64 `json:"duration"`
		Thumbnail  string   `json:"thumbnail"`
		Thumbnails []struct {
			URL string `json:"url"`
		} `json:"thumbnails"`
		Uploader string     `json:"uploader"`
		Formats  []ytFormat `json:"formats"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &data); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Error parsing video details."})
		return
	}

	thumbnail := data.Thumbnail
	if thumbnail == "" && len(data.Thumbnails) > 0 {
		thumbnail = data.Thumbnails[len(data.Thumbnails)-1].URL
	}
	formats := pickFormats(data.Formats)
	if formats == nil {
		formats = []formatOut{}
	}
	writeJSON(w, http.StatusOK, infoResponse{
		Title:     data.Title,
		Duration:  data.Duration,
		Thumbnail: thumbnail,
		Uploader:  data.Uploader,
		Formats:   formats,
	})
}

// handleDownload starts an asynchronous yt-dlp download and returns a jobId.
func handleDownload(w http.ResponseWriter, r *http.Request) {
	var body downloadRequest
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.URL == "" || !isValidURL(body.URL) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Valid external HTTP/HTTPS URL is required"})
		return
	}

	ip := clientIP(r)
	if jm.activeCount(ip) >= maxConcurrentPerIP {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Too many simultaneous downloads. Please wait for your current download to finish."})
		return
	}
	if jm.registerDaily(ip) > dailyQuotaPerIP {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Daily download limit reached. Try again tomorrow."})
		return
	}

	// Clean inputs to avoid any parameter abuse (same regexes as index.js).
	cleanFormat := "best"
	if body.Format != "" && formatInputRe.MatchString(body.Format) {
		cleanFormat = body.Format
	}
	safeResolution := "best"
	if body.Resolution != "" && resInputRe.MatchString(body.Resolution) {
		safeResolution = body.Resolution
	}
	safeOrientation := "landscape"
	if body.Orientation == "portrait" || body.Orientation == "landscape" {
		safeOrientation = body.Orientation
	}

	jobID := strconv.FormatInt(time.Now().UnixMilli(), 10) + randSuffix(6)
	jm.create(jobID)
	jm.addActive(ip, jobID)
	writeJSON(w, http.StatusOK, map[string]string{"jobId": jobID})

	go runDownload(jobID, ip, body.URL, cleanFormat, safeResolution, safeOrientation)
}

// buildDownloadArgs assembles the exact yt-dlp invocation used before.
func buildDownloadArgs(jobID, rawURL, cleanFormat, safeResolution, safeOrientation string) []string {
	args := []string{"--js-runtimes", "node", "--retries", "5", "--fragment-retries", "10", "--socket-timeout", "30", "--no-playlist", "--no-write-thumbnail", "--max-filesize", maxFileSize, "--rm-cache-dir"}

	// Cap requested resolution to MAX_RESOLUTION (last segment after 'x').
	parts := strings.Split(safeResolution, "x")
	cleanRes := parts[len(parts)-1]
	if m := resNumRe.FindStringSubmatch(cleanRes); m != nil {
		if h, err := strconv.Atoi(m[1]); err == nil && h > maxResolution {
			cleanRes = fmt.Sprintf("%dp", maxResolution)
		}
	}
	if !strings.HasSuffix(cleanRes, "p") && cleanRes != "best" {
		cleanRes += "p"
	}

	suffix := ""
	if cleanFormat != "mp3" {
		suffix = " [" + cleanRes + "]"
	}
	// Byte-truncate the title field: long captions (Facebook!) can push the
	// filename over the filesystem's 255-byte component limit (ENAMETOOLONG).
	template := filepath.Join(downloadsDir, "XD-"+jobID+"-%(title).150B"+suffix+".%(ext)s")
	args = append(args, "-o", template)

	switch {
	case cleanFormat == "mp3":
		args = append(args, "-f", "ba", "-x", "--audio-format", "mp3", "--audio-quality", "0")
	case cleanFormat != "" && cleanFormat != "best":
		// The id already passed the picker's short-side cap in /api/info.
		args = append(args, "-f", cleanFormat+"+bestaudio/best")
		args = append(args, "--merge-output-format", "mp4", "--remux-video", "mp4", "--recode-video", "mp4")
	default:
		// Cap the shorter-side axis: width for portrait sources, height for
		// landscape. yt-dlp filters have no OR operator, so one chain per shape.
		side := "height"
		if safeOrientation == "portrait" {
			side = "width"
		}
		chain := strings.Join([]string{
			fmt.Sprintf("bv*[ext=mp4][%s<=%d]+ba[ext=m4a]", side, maxResolution),
			fmt.Sprintf("b[ext=mp4][%s<=%d]", side, maxResolution),
			fmt.Sprintf("bv*[%s<=%d]+ba", side, maxResolution),
			fmt.Sprintf("b[%s<=%d]", side, maxResolution),
			"b",
		}, "/")
		args = append(args, "-f", chain)
		args = append(args, "--merge-output-format", "mp4", "--remux-video", "mp4", "--recode-video", "mp4")
	}

	args = append(args, rawURL)
	return args
}

func runDownload(jobID, ip, rawURL, cleanFormat, safeResolution, safeOrientation string) {
	args := buildDownloadArgs(jobID, rawURL, cleanFormat, safeResolution, safeOrientation)
	cmd := exec.Command("yt-dlp", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		jm.finishJob(jobID, ip, "failed", strPtr("Download process exited with error."), nil)
		return
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		log.Printf("[%s] failed to start yt-dlp: %v", jobID, err)
		jm.finishJob(jobID, ip, "failed", strPtr("Download process exited with error."), nil)
		return
	}

	// Hard timeout: force kill runaway/stuck downloads. The close handling
	// below leaves the final state alone once this has finalized it.
	var timedOut atomic.Bool
	timer := time.AfterFunc(downloadTimeout, func() {
		timedOut.Store(true)
		_ = cmd.Process.Kill()
		jm.finishJob(jobID, ip, "failed", strPtr("Download timed out after 10 minutes."), nil)
	})

	parser := &progressWriter{jobID: jobID}
	_, _ = io.Copy(parser, stdout)
	waitErr := cmd.Wait()
	timer.Stop()

	if timedOut.Load() {
		return
	}
	if waitErr != nil {
		log.Printf("[%s] yt-dlp failed: %s", jobID, tail(stderr.String(), 400))
		msg := "Download process exited with error."
		if extracted := extractYtDlpError(stderr.String()); extracted != nil {
			msg = *extracted
		}
		jm.finishJob(jobID, ip, "failed", strPtr(msg), nil)
		return
	}
	finalizeDownload(jobID, ip)
}

// progressWriter streams yt-dlp stdout and records the latest percentage.
// Progress updates are separated by carriage returns, so keep a rolling buffer
// and scan it globally instead of relying on lines.
type progressWriter struct {
	jobID string
	buf   []byte
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.buf = append(p.buf, b...)
	matches := progressRe.FindAllSubmatch(p.buf, -1)
	if len(matches) > 0 {
		if v, err := strconv.ParseFloat(string(matches[len(matches)-1][1]), 64); err == nil {
			jm.setProgress(p.jobID, v)
		}
		last := matches[len(matches)-1][0]
		if idx := bytes.LastIndex(p.buf, last); idx >= 0 {
			p.buf = append(p.buf[:0], p.buf[idx+len(last):]...)
		}
	}
	if len(p.buf) > 64*1024 {
		p.buf = p.buf[:0]
	}
	return len(b), nil
}

// finalizeDownload locates the fresh file, strips the jobId prefix for a clean
// name (keeping it if that name is taken, so concurrent jobs cannot overwrite
// each other), and marks the job completed.
func finalizeDownload(jobID, ip string) {
	entries, err := os.ReadDir(downloadsDir)
	if err != nil {
		jm.finishJob(jobID, ip, "failed", strPtr("Failed to find downloaded file."), nil)
		return
	}
	prefix := "XD-" + jobID + "-"
	matched := ""
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			matched = e.Name()
			break
		}
	}
	if matched == "" {
		jm.finishJob(jobID, ip, "failed", strPtr("Downloaded file not found in storage."), nil)
		return
	}

	finalName := matched
	cleanName := strings.TrimPrefix(matched, prefix)
	newPath := filepath.Join(downloadsDir, cleanName)
	if _, statErr := os.Stat(newPath); statErr != nil {
		if rnErr := os.Rename(filepath.Join(downloadsDir, matched), newPath); rnErr == nil {
			finalName = cleanName
		}
	}
	fileURL := "/downloads/" + encodePathComponent(finalName)
	jm.finishJob(jobID, ip, "completed", nil, &fileURL)
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	if !jobIDRe.MatchString(jobID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid Job ID format"})
		return
	}
	j, ok := jm.get(jobID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Job not found"})
		return
	}
	writeJSON(w, http.StatusOK, j)
}

// handleThumb proxies thumbnails through the server so the visitor's IP is
// not leaked upstream and the page stays CSP-compliant (img-src 'self').
func handleThumb(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("url")
	if raw == "" || !isValidURL(raw) {
		http.Error(w, "Invalid image URL", http.StatusBadRequest)
		return
	}
	resp, err := thumbClient.Get(raw)
	if err != nil {
		http.Error(w, "Failed to fetch image", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		http.Error(w, "Upstream error", http.StatusBadGateway)
		return
	}
	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		http.Error(w, "Not an image", http.StatusUnsupportedMediaType)
		return
	}
	buf, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024+1))
	if err != nil {
		http.Error(w, "Failed to fetch image", http.StatusBadGateway)
		return
	}
	if len(buf) > 5*1024*1024 {
		http.Error(w, "Image too large", http.StatusRequestEntityTooLarge)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf)
}
