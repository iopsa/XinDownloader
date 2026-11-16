package app

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestIsPrivateIP(t *testing.T) {
	private := []string{
		"127.0.0.1", "127.5.6.7", "10.1.2.3", "172.16.0.1", "172.31.255.255",
		"192.168.1.1", "169.254.10.20", "100.64.0.1", "100.127.255.255",
		"0.0.0.0", "192.0.0.8", "198.18.0.1", "198.19.255.1", "224.0.0.1",
		"::1", "::", "fe80::1", "fc00::1", "fd12:3456::1", "::ffff:192.168.1.1",
	}
	for _, s := range private {
		if !isPrivateIP(net.ParseIP(s)) {
			t.Errorf("%s should be private", s)
		}
	}
	public := []string{"8.8.8.8", "1.1.1.1", "172.32.0.1", "192.0.2.1", "203.0.113.5", "2001:4860:4860::8888"}
	for _, s := range public {
		if isPrivateIP(net.ParseIP(s)) {
			t.Errorf("%s should be public", s)
		}
	}
}

func TestIsValidURLRejectsNonPublicAndInvalid(t *testing.T) {
	bad := []string{
		"", "not a url", "ftp://8.8.8.8/x", "http://localhost/x",
		"http://127.0.0.1/", "http://10.0.0.1/", "http://192.168.1.1/",
		"http://172.16.0.1/", "http://169.254.1.1/", "http://0.0.0.0/",
		"http://224.0.0.1/", "http://[::1]/", "http://[fe80::1]/", "http://[fd00::1]/",
	}
	for _, s := range bad {
		if isValidURL(s) {
			t.Errorf("%q should be rejected", s)
		}
	}
	good := []string{"http://8.8.8.8/", "https://1.1.1.1/path", "http://[2001:4860:4860::8888]/"}
	for _, s := range good {
		if !isValidURL(s) {
			t.Errorf("%q should be accepted", s)
		}
	}
}

func TestExtractYtDlpError(t *testing.T) {
	if got := extractYtDlpError("no errors here\n"); got != nil {
		t.Fatalf("expected nil, got %v", *got)
	}
	stderr := "WARNING: something\n" +
		"ERROR: Unable to download webpage: /home/runner/.cache/yt-dlp/x.log (HTTP Error 403)\n" +
		"ERROR: [tiktok] 7abc: Unable to download JSON metadata\n"
	got := extractYtDlpError(stderr)
	if got == nil || *got != "[tiktok] 7abc: Unable to download JSON metadata" {
		t.Fatalf("unexpected extraction: %v", got)
	}
	long := extractYtDlpError("ERROR: " + strings.Repeat("x", 300))
	if long == nil || len([]rune(*long)) > 160 {
		t.Fatalf("length cap failed: %v", long)
	}
}

func TestRateLimiterWindow(t *testing.T) {
	rl := newRateLimiter(time.Minute, 3, "slow down")
	for i := 0; i < 3; i++ {
		if allowed, _, _ := rl.allow("ip1"); !allowed {
			t.Fatalf("request %d should pass", i+1)
		}
	}
	if allowed, _, _ := rl.allow("ip1"); allowed {
		t.Fatal("4th request should be blocked")
	}
	if allowed, _, _ := rl.allow("ip2"); !allowed {
		t.Fatal("another IP should be unaffected")
	}
}

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }
func f64Ptr(v float64) *float64 {
	return &v
}

func TestPickFormats(t *testing.T) {
	formats := []ytFormat{
		{FormatID: "audio", Vcodec: "none"},                                          // skipped
		{FormatID: "small", Vcodec: "avc1", Width: intPtr(640), Height: intPtr(360)}, // short side 360 -> skipped
		{FormatID: "p720a", Vcodec: "avc1", Width: intPtr(720), Height: intPtr(1280), Tbr: f64Ptr(992)},
		{FormatID: "p720b", Vcodec: "avc1", Width: intPtr(720), Height: intPtr(1280), Tbr: f64Ptr(2240), Filesize: int64Ptr(2900000)},
		{FormatID: "l1080", Vcodec: "avc1", Width: intPtr(1920), Height: intPtr(1080)},
		{FormatID: "fallback", Vcodec: "avc1", Resolution: "1080x1920"},               // dims from resolution string
		{FormatID: "huge", Vcodec: "avc1", Width: intPtr(2160), Height: intPtr(3840)}, // short side 2160 -> skipped
	}
	got := pickFormats(formats)
	wantIDs := []string{"p720b", "l1080", "fallback"}
	if len(got) != len(wantIDs) {
		t.Fatalf("expected %d formats, got %d: %+v", len(wantIDs), len(got), got)
	}
	for i, id := range wantIDs {
		if got[i].FormatID != id {
			t.Errorf("position %d: expected %s, got %s", i, id, got[i].FormatID)
		}
	}
	if got[0].Filesize == nil || *got[0].Filesize != 2900000 {
		t.Errorf("richest bitrate should win for duplicate resolution: %+v", got[0])
	}
}

func TestBuildDownloadArgs(t *testing.T) {
	mp3 := buildDownloadArgs("JOB1", "https://x.test/v", "mp3", "best", "landscape")
	if !hasArgPair(mp3, "-f", "ba") || !hasArgPair(mp3, "--audio-format", "mp3") {
		t.Errorf("mp3 branch wrong: %v", mp3)
	}
	if !strings.Contains(strings.Join(mp3, " "), "XD-JOB1-%(title).150B.%(ext)s") {
		t.Errorf("mp3 template should carry no resolution suffix: %v", mp3)
	}

	portrait := buildDownloadArgs("JOB1", "https://x.test/v", "best", "best", "portrait")
	if !strings.Contains(strings.Join(portrait, " "), "width<=1080") {
		t.Errorf("portrait chain should cap width: %v", portrait)
	}

	capped := buildDownloadArgs("JOB1", "https://x.test/v", "best", "2160x4320", "landscape")
	if !strings.Contains(strings.Join(capped, " "), "[1080p]") {
		t.Errorf("resolution above cap should clamp to 1080p: %v", capped)
	}

	specific := buildDownloadArgs("JOB1", "https://x.test/v", "abc123", "1080x1920", "portrait")
	if !strings.Contains(strings.Join(specific, " "), "abc123+bestaudio/best") {
		t.Errorf("format-specific filter wrong: %v", specific)
	}

	for _, args := range [][]string{portrait, capped, specific} {
		if !hasArgPair(args, "--recode-video", "mp4") {
			t.Errorf("video paths need --recode-video mp4: %v", args)
		}
	}
	for _, args := range [][]string{mp3, portrait, capped, specific} {
		if args[len(args)-1] != "https://x.test/v" {
			t.Errorf("url must be the last argument: %v", args)
		}
	}
}

func hasArgPair(args []string, flag, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}

func TestEncodePathComponent(t *testing.T) {
	cases := map[string]string{
		"Me at the zoo.mp3": "Me%20at%20the%20zoo.mp3",
		"a+b(c)!'.mp4":      "a%2Bb(c)!'.mp4",
		"ünïcode.mp4":       "%C3%BCn%C3%AFcode.mp4",
	}
	for in, want := range cases {
		if got := encodePathComponent(in); got != want {
			t.Errorf("encode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClientIP(t *testing.T) {
	r := &http.Request{Header: http.Header{}, RemoteAddr: "127.0.0.1:5555"}
	if got := clientIP(r); got != "127.0.0.1" {
		t.Errorf("expected 127.0.0.1, got %s", got)
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	if got := clientIP(r); got != "203.0.113.9" {
		t.Errorf("expected first XFF entry, got %s", got)
	}
	r.Header.Del("X-Forwarded-For")
	r.RemoteAddr = "[::ffff:127.0.0.1]:9999"
	if got := clientIP(r); got != "127.0.0.1" {
		t.Errorf("expected normalized mapped address, got %s", got)
	}
}

func TestJobManagerLifecycle(t *testing.T) {
	m := newJobManager()
	m.create("j1")
	j, ok := m.get("j1")
	if !ok || j.Status != "downloading" || j.FileURL != nil {
		t.Fatalf("job not created correctly: %+v", j)
	}
	m.setProgress("j1", 42.5)
	if j, _ = m.get("j1"); j.Progress != 42.5 {
		t.Fatalf("progress not stored: %+v", j)
	}
	fileURL := "/downloads/a.mp4"
	m.finishJob("j1", "ip", "completed", nil, &fileURL)
	if j, _ = m.get("j1"); j.Status != "completed" || j.Progress != 100 || j.FileURL == nil || *j.FileURL != fileURL {
		t.Fatalf("finishJob wrong: %+v", j)
	}
	if _, ok := m.get("missing"); ok {
		t.Fatal("missing job should not exist")
	}
}

func TestHTTPHandlersBasics(t *testing.T) {
	// Static files live in <repo>/public, so run the handler from the repo root.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	srv := httptest.NewServer(newHandler())
	defer srv.Close()

	// Home page carries the same security headers as before.
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("home status = %d, want 200", resp.StatusCode)
	}
	if resp.Header.Get("Content-Security-Policy") == "" {
		t.Error("CSP header missing")
	}

	// The downloads folder must never be listable.
	resp, err = http.Get(srv.URL + "/downloads/")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("downloads dir status = %d, want 404", resp.StatusCode)
	}

	// Empty JSON body behaves like express.json: handler validation answers.
	req, _ := http.NewRequest("POST", srv.URL+"/api/info", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 400 || !strings.Contains(string(body), "URL is required") {
		t.Errorf("empty body: status=%d body=%s", resp.StatusCode, body)
	}

	// Status endpoint validates the jobId shape.
	resp, err = http.Get(srv.URL + "/api/status/bad!id")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("bad job id status = %d, want 400", resp.StatusCode)
	}
}
