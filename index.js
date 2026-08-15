const express = require('express');
const helmet = require('helmet');
const { spawn } = require('child_process');
const path = require('path');
const fs = require('fs');
const rateLimit = require('express-rate-limit');

const app = express();
const PORT = process.env.PORT || 3000;

// A reverse proxy sits in front; trust it so rate-limit & IP extraction work
app.set('trust proxy', 1);

// Security headers (prevent MIME sniffing, clickjacking, etc.)
app.use(helmet());

// Rate limiting: max 15 requests per minute per IP
const apiLimiter = rateLimit({
  windowMs: 1 * 60 * 1000, // 1 minute
  max: 15,
  message: { error: 'Too many requests from this IP, please try again after a minute.' },
  standardHeaders: true,
  legacyHeaders: false,
});

app.use(express.json({ limit: '10kb' }));
app.use(express.static(path.join(__dirname, 'public')));
app.use('/api/', apiLimiter);

const DOWNLOADS_DIR = path.join(__dirname, 'public', 'downloads');
if (!fs.existsSync(DOWNLOADS_DIR)) {
  fs.mkdirSync(DOWNLOADS_DIR, { recursive: true });
}

// Anti-abuse limits (public instance, no login)
const MAX_RESOLUTION = 1080;        // cap offered/requested height
const MAX_FILESIZE = '2G';          // hard cap on download size
const MAX_CONCURRENT_PER_IP = 2;    // simultaneous downloads per IP
const DAILY_QUOTA_PER_IP = 30;      // max downloads per IP per day
const DOWNLOAD_TIMEOUT = 10 * 60 * 1000; // force kill after 10 min
const JOB_TTL = 10 * 60 * 1000;     // remove finished job from memory after 10 min

const jobs = {};                    // in-memory job store (lightweight, TTL-cleaned)
const ipDaily = {};                 // ip -> { date, count }
const ipActive = {};                // ip -> Set of active jobIds

function todayKey() {
  return new Date().toISOString().slice(0, 10);
}

function registerDaily(ip) {
  const k = todayKey();
  if (!ipDaily[ip] || ipDaily[ip].date !== k) {
    ipDaily[ip] = { date: k, count: 0 };
  }
  ipDaily[ip].count += 1;
  return ipDaily[ip].count;
}

function activeCount(ip) {
  return (ipActive[ip] && ipActive[ip].size) || 0;
}

function addActive(ip, jobId) {
  if (!ipActive[ip]) ipActive[ip] = new Set();
  ipActive[ip].add(jobId);
}

function removeActive(ip, jobId) {
  if (ipActive[ip]) ipActive[ip].delete(jobId);
}

// Finalize a job: set status, then schedule lightweight TTL cleanup
function finishJob(jobId, ip, status, error, fileUrl) {
  jobs[jobId].status = status;
  jobs[jobId].error = error || null;
  jobs[jobId].progress = status === 'completed' ? 100 : jobs[jobId].progress;
  if (fileUrl) jobs[jobId].fileUrl = fileUrl;
  removeActive(ip, jobId);
  setTimeout(() => { delete jobs[jobId]; }, JOB_TTL);
}

// Clean up files older than 5 minutes
setInterval(() => {
  const now = Date.now();
  fs.readdir(DOWNLOADS_DIR, (err, files) => {
    if (err) return;
    files.forEach(file => {
      if (file === '.keep') return;
      const filePath = path.join(DOWNLOADS_DIR, file);
      fs.stat(filePath, (err, stats) => {
        if (err) return;
        if (now - stats.mtimeMs > 5 * 60 * 1000) {
          fs.unlink(filePath, (err) => {
            if (!err) console.log(`Deleted expired file: ${file}`);
          });
        }
      });
    });
  });
}, 30000);

// Basic SSRF protection and URL validation helper
const dns = require('dns').promises;

// Returns true if the given IP (v4 or v6) is private/loopback/link-local/etc.
function isPrivateIp(ip) {
  if (typeof ip !== 'string') return true;

  // IPv4-mapped IPv6 (::ffff:1.2.3.4)
  const mapped = ip.match(/^::ffff:(\d+\.\d+\.\d+\.\d+)$/);
  if (mapped) ip = mapped[1];

  // IPv6
  if (ip.includes(':')) {
    const lower = ip.toLowerCase();
    if (lower === '::1') return true;                 // loopback
    if (lower.startsWith('fe80')) return true;         // link-local
    if (lower.startsWith('fc') || lower.startsWith('fd')) return true; // ULA
    if (lower === '::') return true;
    return false;
  }

  // IPv4
  const parts = ip.split('.').map(Number);
  if (parts.length !== 4 || parts.some(n => Number.isNaN(n) || n < 0 || n > 255)) return true;
  const [a, b] = parts;
  if (a === 0) return true;                            // 0.0.0.0/8
  if (a === 10) return true;                           // 10/8
  if (a === 127) return true;                          // 127/8 loopback
  if (a === 169 && b === 254) return true;             // 169.254/16 link-local
  if (a === 172 && b >= 16 && b <= 31) return true;    // 172.16/12
  if (a === 192 && b === 168) return true;             // 192.168/16
  if (a === 100 && b >= 64 && b <= 127) return true;   // 100.64/10 CGNAT
  if (a === 192 && b === 0 && parts[2] === 0) return true; // 192.0.0/24
  if (a === 198 && b >= 18 && b <= 19) return true;    // 198.18/15 benchmark
  if (a >= 224) return true;                           // multicast / reserved
  return false;
}

// Async SSRF-safe URL check: parse, then resolve DNS and reject internal IPs
async function isValidUrl(urlString) {
  let parsed;
  try {
    parsed = new URL(urlString);
  } catch (e) {
    return false;
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return false;
  }

  const hostname = parsed.hostname.toLowerCase();
  if (hostname === 'localhost') return false;

  // Resolve hostname to all IPs (handles both IP literals and domains)
  let addresses;
  try {
    addresses = await dns.lookup(hostname, { all: true });
  } catch (e) {
    return false; // unresolved / invalid -> reject
  }
  if (!addresses.length) return false;

  // Reject if ANY resolved address is private/internal
  for (const { address } of addresses) {
    if (isPrivateIp(address)) return false;
  }
  return true;
}

// Endpoint to fetch video info
app.post('/api/info', async (req, res) => {
  const { url } = req.body;
  if (!url || !(await isValidUrl(url))) {
    return res.status(400).json({ error: 'Valid external HTTP/HTTPS URL is required' });
  }

  const ytDlp = spawn('yt-dlp', ['--js-runtimes', 'node', '-J', '--no-playlist', '--max-filesize', MAX_FILESIZE, url]);
  let output = '';
  let errorOutput = '';

  ytDlp.stdout.on('data', (data) => { output += data.toString(); });
  ytDlp.stderr.on('data', (data) => { errorOutput += data.toString(); });

  ytDlp.on('close', (code) => {
    if (code !== 0) {
      return res.status(500).json({ error: 'Failed to retrieve video details. Make sure the URL is valid.' });
    }
    try {
      const data = JSON.parse(output);
      const seen = new Set();
      const formats = [];
      for (const f of (data.formats || [])) {
        if (f.resolution === 'audio only' || f.vcodec === 'none' || !f.resolution) continue;
        
        const match = f.resolution.match(/(?:(\d+)x)?(\d+)/);
        const height = match ? parseInt(match[2], 10) : 0;
        if (height < 480 || height > MAX_RESOLUTION) continue;

        if (!seen.has(f.resolution)) {
          seen.add(f.resolution);
          formats.push({
            format_id: f.format_id,
            ext: 'mp4',
            resolution: f.resolution,
            filesize: f.filesize || f.filesize_approx || null,
            vcodec: f.vcodec,
            acodec: f.acodec,
          });
        }
      }

      res.json({
        title: data.title,
        duration: data.duration,
        thumbnail: data.thumbnail || (data.thumbnails && data.thumbnails.length ? data.thumbnails[data.thumbnails.length - 1].url : ''),
        uploader: data.uploader,
        formats: formats
      });
    } catch (e) {
      res.status(500).json({ error: 'Error parsing video details.' });
    }
  });
});

// Endpoint to start download
app.post('/api/download', async (req, res) => {
  const { url, format, resolution } = req.body;
  if (!url || !(await isValidUrl(url))) {
    return res.status(400).json({ error: 'Valid external HTTP/HTTPS URL is required' });
  }

  const clientIp = req.headers['x-forwarded-for']?.split(',')[0].trim() || req.socket.remoteAddress || 'unknown';

  // Anti-abuse: concurrent + daily quota per IP
  if (activeCount(clientIp) >= MAX_CONCURRENT_PER_IP) {
    return res.status(429).json({ error: 'Too many simultaneous downloads. Please wait for your current download to finish.' });
  }
  if (registerDaily(clientIp) > DAILY_QUOTA_PER_IP) {
    return res.status(429).json({ error: 'Daily download limit reached. Try again tomorrow.' });
  }

  // Clean inputs to avoid any parameter abuse
  const cleanFormat = (format && /^[a-zA-Z0-9+]+$/.test(format)) ? format : 'best';
  const safeResolution = (resolution && /^[a-zA-Z0-9]+$/.test(resolution)) ? resolution : 'best';

  const jobId = Date.now().toString() + Math.random().toString(36).substring(2, 8);
  jobs[jobId] = { status: 'downloading', progress: 0, fileUrl: null, error: null };
  addActive(clientIp, jobId);

  res.json({ jobId });

  const args = ['--js-runtimes', 'node', '--no-playlist', '--no-write-thumbnail', '--max-filesize', MAX_FILESIZE, '--rm-cache-dir'];

  // Cap requested resolution to MAX_RESOLUTION to limit bandwidth/disk abuse
  let cleanRes = safeResolution.split('x').pop();
  const resMatch = cleanRes.match(/^(\d+)p?$/);
  if (resMatch) {
    const h = parseInt(resMatch[1], 10);
    if (h > MAX_RESOLUTION) cleanRes = `${MAX_RESOLUTION}p`;
  }
  if (!cleanRes.endsWith('p') && cleanRes !== 'best') cleanRes += 'p';

  const suffix = (cleanFormat === 'mp3') ? '' : ` [${cleanRes}]`;
  const template = path.join(DOWNLOADS_DIR, `XINU-${jobId}-%(title)s${suffix}.%(ext)s`);
  args.push('-o', template);

  if (cleanFormat === 'mp3') {
    args.push('-f', 'ba', '-x', '--audio-format', 'mp3', '--audio-quality', '0');
  } else if (cleanFormat && cleanFormat !== 'best') {
    const heightCap = `[height<=${MAX_RESOLUTION}]`;
    args.push('-f', `${cleanFormat}${heightCap}+bestaudio/best`);
    args.push('--merge-output-format', 'mp4');
  } else {
    args.push('-f', `bestvideo[ext=mp4][height<=${MAX_RESOLUTION}]+bestaudio[ext=m4a]/best[ext=mp4][height<=${MAX_RESOLUTION}]/best[height<=${MAX_RESOLUTION}]`);
  }

  args.push(url);

  const ytDlp = spawn('yt-dlp', args);

  // Hard timeout: force kill runaway/stuck downloads
  const killTimer = setTimeout(() => {
    ytDlp.kill('SIGKILL');
    finishJob(jobId, clientIp, 'failed', 'Download timed out after 10 minutes.');
  }, DOWNLOAD_TIMEOUT);

  ytDlp.stdout.on('data', (data) => {
    const text = data.toString();
    const match = text.match(/\[download\]\s+(\d+\.\d+)%/);
    if (match) {
      jobs[jobId].progress = parseFloat(match[1]);
    }
  });

  ytDlp.on('close', (code) => {
    clearTimeout(killTimer);
    if (code !== 0) {
      finishJob(jobId, clientIp, 'failed', 'Download process exited with error.');
      return;
    }

    fs.readdir(DOWNLOADS_DIR, (err, files) => {
      if (err) {
        finishJob(jobId, clientIp, 'failed', 'Failed to find downloaded file.');
        return;
      }

      const matchedFile = files.find(f => f.startsWith(`XINU-${jobId}-`));
      if (matchedFile) {
        const cleanName = matchedFile.replace(`XINU-${jobId}-`, '');
        const oldPath = path.join(DOWNLOADS_DIR, matchedFile);
        const newPath = path.join(DOWNLOADS_DIR, cleanName);

        fs.rename(oldPath, newPath, (renameErr) => {
          if (renameErr) {
            finishJob(jobId, clientIp, 'completed', null, `/downloads/${encodeURIComponent(matchedFile)}`);
          } else {
            finishJob(jobId, clientIp, 'completed', null, `/downloads/${encodeURIComponent(cleanName)}`);
          }
        });
      } else {
        finishJob(jobId, clientIp, 'failed', 'Downloaded file not found in storage.');
      }
    });
  });
});

// Proxy thumbnails through the server so the visitor's IP is not leaked to
// the remote host and the page stays CSP-compliant (img-src 'self').
app.get('/api/thumb', async (req, res) => {
  const { url } = req.query;
  if (!url || typeof url !== 'string' || !(await isValidUrl(url))) {
    return res.status(400).send('Invalid image URL');
  }
  try {
    const upstream = await fetch(url, { redirect: 'follow', signal: AbortSignal.timeout(8000) });
    if (!upstream.ok) return res.status(502).send('Upstream error');
    const type = upstream.headers.get('content-type') || '';
    if (!type.startsWith('image/')) return res.status(415).send('Not an image');
    const buf = Buffer.from(await upstream.arrayBuffer());
    if (buf.length > 5 * 1024 * 1024) return res.status(413).send('Image too large');
    res.set('Content-Type', type);
    res.set('Cache-Control', 'public, max-age=86400');
    res.send(buf);
  } catch (e) {
    res.status(502).send('Failed to fetch image');
  }
});

app.get('/api/status/:jobId', (req, res) => {
  const { jobId } = req.params;
  // Basic input validation on jobId to prevent directory traversal
  if (!jobId || !/^[a-zA-Z0-9]+$/.test(jobId)) {
    return res.status(400).json({ error: 'Invalid Job ID format' });
  }
  const job = jobs[jobId];
  if (!job) {
    return res.status(404).json({ error: 'Job not found' });
  }
  res.json(job);
});

app.listen(PORT, () => {
  console.log(`XINU server running at http://localhost:${PORT}`);
});
