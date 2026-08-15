# XINU — Video & Audio Downloader

A lightweight public web downloader that wraps [`yt-dlp`](https://github.com/yt-dlp/yt-dlp) behind a clean macOS-style UI. Paste a video URL, pick a format, and download.

> **Note:** This service is intended for downloading content you have the right to access. Respect the terms of service of the source platforms and applicable copyright laws.

## Features

- **Video & audio extraction** via `yt-dlp` (YouTube, Twitter/X, and many other supported sites).
- **Format picker** with a custom macOS-style dropdown:
  - Best Quality (Auto MP4) — *default: Audio Only (MP3)*
  - Audio Only (MP3)
  - Per-resolution options (480p up to 1080p) returned by the source.
- **Live progress** via status polling (`/api/status/:jobId`).
- **Thumbnail preview** proxied through the server (no visitor IP leak to the source host).
- **Auto-cleanup** of downloaded files older than 5 minutes.

## Security & Abuse Protection

| Control | Description |
| --- | --- |
| **SSRF protection** | All input URLs are DNS-resolved and every resolved IP is checked against private/loopback/link-local/CGNAT ranges. Both the download flow and the thumbnail proxy reject internal targets (handles decimal/hex IPs, `localhost`, `169.254.x`, etc.). |
| **Security headers** | `helmet` adds `Content-Security-Policy`, `X-Content-Type-Options`, `X-Frame-Options`, `Strict-Transport-Security`, `Referrer-Policy`, etc. |
| **Rate limiting** | `express-rate-limit`: 15 requests/minute/IP on `/api/*`. |
| **Anti-abuse quotas** | Max 2 concurrent downloads and 30 downloads/day per IP. |
| **Size & resolution caps** | Downloads capped at 1080p and 2 GB (`--max-filesize`). |
| **Process timeout** | Each `yt-dlp` run is force-killed (`SIGKILL`) after 10 minutes. |
| **Request body limit** | `express.json({ limit: '10kb' })` to mitigate payload DoS. |
| **Job TTL** | Completed/failed jobs are removed from memory after 10 minutes (no DB, lightweight). |
| **Thumbnail proxy** | Remote thumbnails are fetched server-side and served from `/api/thumb`, keeping `img-src 'self'` strict and hiding visitor IPs. |

## API Reference

### `POST /api/info`
Request body:
```json
{ "url": "https://example.com/video" }
```
Returns video `title`, `duration`, `thumbnail`, `uploader`, and an array of `formats` (filtered to 480p–1080p).

### `POST /api/download`
Request body:
```json
{ "url": "https://example.com/video", "format": "mp3", "resolution": "best" }
```
Returns `{ "jobId": "..." }`. `format` is one of `best`, `mp3`, or a `format_id` from `/api/info`. Resolution is capped to 1080p.

### `GET /api/status/:jobId`
Returns `{ status, progress, fileUrl, error }` where `status` is `downloading`, `completed`, or `failed`.

### `GET /api/thumb?url=...`
Server-side image proxy used for thumbnail previews. Only fetches `image/*` content up to 5 MB.

## Installation

### Requirements
- Node.js 18+
- `yt-dlp` available on `PATH`
- `ffmpeg` available on `PATH` (required by `yt-dlp` for MP3/merging)
- (optional) PM2 for process management

### Fresh install on a new server

```bash
# 1. Clone (private repo — use your GitHub token / SSH key)
git clone https://github.com/x-inu/xinu-downloader.git
cd xinu-downloader

# 2. Install Node.js 18+ (if not present), then dependencies
npm install

# 3. Install system dependencies
#    Debian/Ubuntu:
sudo apt update && sudo apt install -y ffmpeg
#    yt-dlp (system-wide):
sudo curl -L https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp -o /usr/local/bin/yt-dlp
sudo chmod +x /usr/local/bin/yt-dlp
#    keep yt-dlp updated:
sudo yt-dlp -U

# 4. Run
PORT=3005 node index.js
```

## Running

Direct:
```bash
PORT=3005 node index.js
```

With PM2 (see `ecosystem.config.js`):
```bash
pm2 start ecosystem.config.js
# restart after code changes:
pm2 restart xinu-downloader
```

The app serves the frontend from `public/` and stores downloads in `public/downloads/`.

## Production deploy with PM2

```bash
# install PM2 globally
sudo npm install -g pm2

# start (config in ecosystem.config.js: name, cwd, PORT)
pm2 start ecosystem.config.js
pm2 save
pm2 startup   # enable auto-start on boot
```

To update on the server later:
```bash
git pull
npm install
pm2 restart xinu-downloader
```

## Configuration

Edit the constants near the top of `index.js` to tune limits:

- `MAX_RESOLUTION` — max offered/requested height (default `1080`).
- `MAX_FILESIZE` — hard download size cap passed to `yt-dlp` (default `2G`).
- `MAX_CONCURRENT_PER_IP` — simultaneous downloads per IP (default `2`).
- `DAILY_QUOTA_PER_IP` — max downloads per IP per day (default `30`).
- `DOWNLOAD_TIMEOUT` — force-kill timeout for a download (default `10m`).
- `JOB_TTL` — memory retention for finished jobs (default `10m`).

Rate limit and port are configured in `index.js` and `ecosystem.config.js` respectively.

## Notes

- `yt-dlp` is spawned as a child process. For stronger isolation on a public host, run the process as a non-root user and/or inside a sandboxed container.
- Keep `yt-dlp` updated to avoid known extractor vulnerabilities.
