# XinDownloader

XinDownloader is a self-hosted website for downloading videos. Paste a link,
inspect the source, choose a format, and download. It works with YouTube,
TikTok, Facebook, Twitter/X, Reddit, and any other site supported by
[yt-dlp](https://github.com/yt-dlp/yt-dlp).

> Use it responsibly: only download media you have permission to download, and
> respect creators' copyrights. You are responsible for how your server is used.

## Features

- Inspect a video link: title, duration, thumbnail, and available formats
- Download MP4 video or MP3 audio (best quality or a chosen resolution, up to 1080p)
- Portrait sources (TikTok, Shorts, Reels) keep their best quality
- Files on the server are deleted automatically after 5 minutes

## Requirements

All free software:

- **Go 1.24+** — one-time build only
- **Python 3 + pip** — runs yt-dlp
- **yt-dlp** with the `curl-cffi` extra — the download engine
- **ffmpeg** — audio extraction and merging
- **Git**

## Installation (Ubuntu/Debian)

### 1. Install Git and Python

```bash
sudo apt update && sudo apt install -y git python3-pip
python3 -m pip --version
```

### 2. Install Go (one time, to build)

```bash
curl -fsSL https://go.dev/dl/go1.24.4.linux-amd64.tar.gz | sudo tar -C /usr/local -xzf -
echo 'export PATH=$PATH:/usr/local/go/bin' | sudo tee /etc/profile.d/go.sh
source /etc/profile.d/go.sh
go version
```

Use `arm64` instead of `amd64` on ARM servers.

### 3. Get the code

```bash
sudo mkdir -p /home/downloader
sudo chown -R $USER /home/downloader
git clone https://codeberg.org/x-inu/XinDownloader.git /home/downloader
cd /home/downloader
```

Mirrors: [GitHub](https://github.com/iopsa/XinDownloader) ·
[Codeberg](https://codeberg.org/x-inu/XinDownloader) ·
[GitLab](https://gitlab.com/Xinu/XinDownloader) ·
[Gitea](https://gitea.com/xinu/XinDownloader) ·
[Hugging Face](https://huggingface.co/xiomp/xindownloader)

### 4. Build

```bash
CGO_ENABLED=0 go build -o xindownloader .
ls -la xindownloader   # a ~10 MB file means success
```

### 5. Install ffmpeg

```bash
sudo apt update && sudo apt install -y ffmpeg
```

### 6. Install yt-dlp

```bash
sudo python3 -m pip install -U "yt-dlp[curl-cffi]" --break-system-packages
yt-dlp --version
```

Run this again every 1–2 months so TikTok/Facebook links keep working.

### 7. Try it

```bash
PORT=3005 ./xindownloader
```

Open `http://YOUR-SERVER-IP:3005` in a browser. Press `Ctrl+C` to stop.
If it is unreachable from outside: `sudo ufw allow 3005`.

### 8. Run permanently with systemd

Ubuntu's built-in service manager starts XinDownloader on boot and restarts it automatically if it crashes.

```bash
sudo cp xindownloader.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now xindownloader
sudo systemctl status xindownloader --no-pager
```

To view logs:

```bash
sudo journalctl -u xindownloader -f
```

## Updating

```bash
cd /home/downloader
git pull
CGO_ENABLED=0 go build -o xindownloader .
sudo systemctl restart xindownloader
```

## Limits

| Limit | Default |
|---|---|
| Scan + download actions | 15 / minute / IP |
| Simultaneous downloads | 2 per IP |
| Daily quota | 30 downloads per IP |
| Max quality | 1080p (measured on the short side) |
| Max file size | 2 GB |
| File retention | 5 minutes |

These values live at the top of `config.go`.

## Troubleshooting

| Problem | Fix |
|---|---|
| "Too many requests" | Wait a minute, then try again |
| TikTok/Facebook links fail | Update yt-dlp (step 6), then `sudo systemctl restart xindownloader` |
| Download stops midway | The server restarted; try again |
| Result file unavailable | It expired after 5 minutes; download again |
| Anything else | Check `sudo journalctl -u xindownloader --since "5 min ago"` |

## Technical notes

- Backend: Go (single static binary). Frontend: plain HTML/CSS/JS in `public/`.
- Layout: `main.go` at the root is the entry point; all server code lives in `internal/app/` (package `app`, entry `app.Run()`); static frontend in `public/`.
- Process manager: `xindownloader.service` (systemd, port 3005).
- API: `POST /api/info`, `POST /api/download`, `GET /api/status/:jobId`, `GET /api/thumb`.
- Current version: `v0.1.0`.
