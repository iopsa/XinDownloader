const searchBtn = document.getElementById('search-btn');
const urlForm = document.getElementById('url-form');
const urlInput = document.getElementById('url-input');
const errorBox = document.getElementById('error-box');
const infoCard = document.getElementById('info-card');
const videoThumb = document.getElementById('video-thumb');
const videoTitle = document.getElementById('video-title');
const videoAuthor = document.getElementById('video-author');
const videoDuration = document.getElementById('video-duration');
const formatCount = document.getElementById('format-count');
const formatSelect = document.getElementById('format-select');
const downloadBtn = document.getElementById('download-btn');
const progressContainer = document.getElementById('progress-container');
const progressBar = document.getElementById('progress-bar');
const progressBarTrack = progressBar.parentElement;
const statusLabel = document.getElementById('status-label');
const statusPercent = document.getElementById('status-percent');
const finalDownloadLink = document.getElementById('final-download-link');
const manifestStatus = document.getElementById('manifest-status');
const dropdownTrigger = document.getElementById('dropdown-trigger');
const dropdownTriggerLabel = dropdownTrigger.querySelector('span');
const dropdownMenu = document.getElementById('dropdown-menu');

let currentUrl = '';

// Orientation of the inspected source, derived from the scan's format
// dimensions. Sent with the download request so the server can cap the
// shorter side (width for portrait, height for landscape).
let currentOrientation = 'landscape';
// Mirror of the server's 10-minute force-kill timeout, so the status poller
// gives up (with a clear message) around the same time as the download job.
const SERVER_DOWNLOAD_TIMEOUT = 10 * 60 * 1000;

function formatDuration(seconds) {
  if (!Number.isFinite(seconds) || seconds < 0) return '--:--';
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const remainingSeconds = Math.floor(seconds % 60);
  return hours
    ? `${hours}:${String(minutes).padStart(2, '0')}:${String(remainingSeconds).padStart(2, '0')}`
    : `${minutes}:${String(remainingSeconds).padStart(2, '0')}`;
}

function ensureToastContainer() {
  let container = document.getElementById('toast-container');
  if (!container) {
    container = document.createElement('div');
    container.id = 'toast-container';
    container.setAttribute('aria-live', 'polite');
    container.setAttribute('aria-atomic', 'true');
    document.body.appendChild(container);
  }
  return container;
}

function toast(message, type = 'success', duration = 2800) {
  const container = ensureToastContainer();
  const el = document.createElement('div');
  el.className = `glass-toast ${type}`;
  const icons = {
    success: '<svg class="glass-toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path stroke-linecap="round" stroke-linejoin="round" d="M9 12.75 11.25 15 15 9.75M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z"/></svg>',
    error: '<svg class="glass-toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path stroke-linecap="round" stroke-linejoin="round" d="M12 9v3.75m0 3.75h.008v.008H12V16.5Zm9-4.5a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z"/></svg>',
    info: '<svg class="glass-toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path stroke-linecap="round" stroke-linejoin="round" d="M12 10.5v6m0-9h.008v.008H12V7.5Zm9 4.5a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z"/></svg>'
  };
  el.innerHTML = `${icons[type] || icons.info}<div class="glass-toast-body"></div><button class="glass-toast-close" type="button" aria-label="Close notification">&times;</button>`;
  el.querySelector('.glass-toast-body').textContent = message;
  container.appendChild(el);
  requestAnimationFrame(() => el.classList.add('show'));

  let removed = false;
  const remove = () => {
    if (removed) return;
    removed = true;
    el.classList.add('hide');
    el.classList.remove('show');
    setTimeout(() => el.remove(), 220);
  };

  el.querySelector('.glass-toast-close').addEventListener('click', remove);
  setTimeout(remove, duration);
}

function showError(message) {
  errorBox.textContent = message;
  errorBox.style.display = 'block';
  toast(message, 'error');
}

function closeDropdown() {
  dropdownMenu.classList.remove('show');
  dropdownTrigger.classList.remove('open');
  dropdownTrigger.setAttribute('aria-expanded', 'false');
}

function openDropdown() {
  dropdownMenu.classList.add('show');
  dropdownTrigger.classList.add('open');
  dropdownTrigger.setAttribute('aria-expanded', 'true');
  dropdownMenu.querySelector('.active')?.focus();
}

dropdownTrigger.addEventListener('click', (event) => {
  event.stopPropagation();
  if (dropdownMenu.classList.contains('show')) closeDropdown();
  else openDropdown();
});

document.addEventListener('click', closeDropdown);

dropdownTrigger.addEventListener('keydown', (event) => {
  if (event.key === 'ArrowDown' || event.key === 'Enter' || event.key === ' ') {
    event.preventDefault();
    if (!dropdownMenu.classList.contains('show')) openDropdown();
  }
});

dropdownMenu.addEventListener('keydown', (event) => {
  const items = Array.from(dropdownMenu.querySelectorAll('.dropdown-item'));
  const currentIndex = items.indexOf(document.activeElement);

  if (event.key === 'Escape') {
    closeDropdown();
    dropdownTrigger.focus();
  } else if (event.key === 'ArrowDown') {
    event.preventDefault();
    items[(currentIndex + 1) % items.length]?.focus();
  } else if (event.key === 'ArrowUp') {
    event.preventDefault();
    items[(currentIndex - 1 + items.length) % items.length]?.focus();
  } else if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault();
    document.activeElement.click();
  }
});

function updateCustomDropdownUI() {
  dropdownMenu.innerHTML = '';
  const options = Array.from(formatSelect.options);
  formatCount.textContent = `${String(options.length).padStart(2, '0')} formats`;

  options.forEach((option) => {
    const item = document.createElement('div');
    item.className = 'dropdown-item';
    item.setAttribute('data-value', option.value);
    item.setAttribute('role', 'option');
    item.setAttribute('tabindex', '-1');
    item.textContent = option.textContent;

    if (option.value === formatSelect.value) {
      item.classList.add('active');
      item.setAttribute('aria-selected', 'true');
      dropdownTriggerLabel.textContent = option.textContent;
    } else {
      item.setAttribute('aria-selected', 'false');
    }

    item.addEventListener('click', () => {
      formatSelect.value = option.value;
      dropdownTriggerLabel.textContent = option.textContent;
      updateCustomDropdownUI();
      closeDropdown();
      dropdownTrigger.focus();
    });
    dropdownMenu.appendChild(item);
  });
}

function updateProgress(value) {
  const progress = Math.max(0, Math.min(100, Number(value) || 0));
  progressBar.style.width = `${progress}%`;
  progressBarTrack.setAttribute('aria-valuenow', String(Math.round(progress)));
  statusPercent.textContent = `${Math.round(progress)}%`;
}

updateCustomDropdownUI();

urlForm.addEventListener('submit', async (event) => {
  event.preventDefault();
  const url = urlInput.value.trim();
  if (!url) return;

  searchBtn.disabled = true;
  searchBtn.querySelector('span').textContent = 'Inspecting...';
  errorBox.style.display = 'none';
  progressContainer.style.display = 'none';
  finalDownloadLink.hidden = true;
  formatSelect.value = 'mp3';
  updateCustomDropdownUI();
  closeDropdown();

  infoCard.classList.remove('is-visible');
  manifestStatus.textContent = 'MEDIA / SCANNING';

  try {
    const response = await fetch('/api/info', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url })
    });

    const data = await response.json();
    if (!response.ok) throw new Error(data.error || 'Failed to retrieve video info');

    currentUrl = url;
    currentOrientation = 'landscape';
    videoTitle.textContent = data.title;
    videoAuthor.textContent = data.uploader || 'Unknown source';
    videoDuration.textContent = formatDuration(data.duration);
    videoThumb.src = data.thumbnail
      ? `/api/thumb?url=${encodeURIComponent(data.thumbnail)}`
      : "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='640' height='360'%3E%3Crect width='640' height='360' fill='%230a0d0b'/%3E%3Cpath d='M280 135v90l100-45z' fill='none' stroke='%23b7c4a3'/%3E%3Ctext x='50%25' y='80%25' fill='%2383877d' font-family='monospace' font-size='12' text-anchor='middle'%3ENO PREVIEW%3C/text%3E%3C/svg%3E";

    formatSelect.innerHTML = `
      <option value="best">Best Quality (Auto MP4)</option>
      <option value="mp3" selected>Audio Only (MP3)</option>
    `;

    if (data.formats?.length) {
      let bestShort = 0;
      data.formats.forEach((format) => {
        const dims = format.resolution.match(/^(\d+)x(\d+)$/);
        let w = 0, h = 0;
        if (dims) {
          w = parseInt(dims[1], 10);
          h = parseInt(dims[2], 10);
        }
        if (w > 0 && h > 0) {
          const shortSide = Math.min(w, h);
          if (shortSide >= bestShort) {
            bestShort = shortSide;
            currentOrientation = w < h ? 'portrait' : 'landscape';
          }
        }

        // Build a human-friendly label. For portrait sources the well-known
        // quality tier is the SHORT side (480/720/1080 — the same numbers
        // people know from landscape video). Tag portrait sources so users
        // understand the video shape.
        let qualityLabel = format.resolution;
        if (w > 0 && h > 0) {
          const shortSide = Math.min(w, h);
          const isPortrait = w < h;
          qualityLabel = `${shortSide}p${isPortrait ? ' Portrait' : ''}`;
        }
        const size = format.filesize ? ` — ${(format.filesize / (1024 * 1024)).toFixed(1)} MB` : '';
        const option = document.createElement('option');
        option.value = format.format_id;
        option.textContent = `${qualityLabel} / MP4${size}`;
        formatSelect.appendChild(option);
      });
    }

    formatSelect.value = 'mp3';
    updateCustomDropdownUI();
    manifestStatus.textContent = 'MEDIA / READY';
    infoCard.classList.add('is-visible');
    requestAnimationFrame(() => infoCard.scrollIntoView({
      behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth',
      block: 'start'
    }));
  } catch (error) {
    manifestStatus.textContent = 'MEDIA / ERROR';
    showError(error.message);
  } finally {
    searchBtn.disabled = false;
    searchBtn.querySelector('span').textContent = 'Inspect source';
  }
});

downloadBtn.addEventListener('click', async () => {
  const format = formatSelect.value;
  const selectedOption = formatSelect.options[formatSelect.selectedIndex];
  let resolution = 'best';

  if (selectedOption && format !== 'best' && format !== 'mp3') {
    const match = selectedOption.textContent.match(/^(\S+)/);
    if (match) resolution = match[1];
  }

  downloadBtn.disabled = true;
  downloadBtn.querySelector('span').textContent = 'Transfer active';
  progressContainer.style.display = 'flex';
  updateProgress(0);
  statusLabel.textContent = 'Preparing transfer...';
  finalDownloadLink.hidden = true;

  try {
    const response = await fetch('/api/download', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url: currentUrl, format, resolution, orientation: currentOrientation })
    });

    const data = await response.json();
    if (!response.ok) throw new Error(data.error || 'Failed to start download');
    pollStatus(data.jobId);
  } catch (error) {
    showError(error.message);
    downloadBtn.disabled = false;
    downloadBtn.querySelector('span').textContent = 'Begin download';
  }
});

function pollStatus(jobId) {
  const pollInterval = 2000;                                   // 2s keeps request volume low
  const maxPolls = Math.ceil((SERVER_DOWNLOAD_TIMEOUT + 60000) / pollInterval); // cover the 10-min server timeout
  let polls = 0;
  let consecutiveErrors = 0;

  const interval = setInterval(async () => {
    polls += 1;
    if (polls > maxPolls) {
      clearInterval(interval);
      statusLabel.textContent = 'Transfer too slow';
      showError('Download is taking longer than expected. Please try again.');
      downloadBtn.disabled = false;
      downloadBtn.querySelector('span').textContent = 'Begin download';
      return;
    }

    let data;
    try {
      const response = await fetch(`/api/status/${jobId}`);
      if (!response.ok) throw new Error(`status ${response.status}`);
      data = await response.json();
      consecutiveErrors = 0;
    } catch (error) {
      // Transient network hiccups or a brief rate-limit blip should not
      // abandon an ongoing download — tolerate a few misses first.
      consecutiveErrors += 1;
      if (consecutiveErrors >= 5) {
        clearInterval(interval);
        statusLabel.textContent = 'Connection interrupted';
        showError('Lost connection while checking download status.');
        downloadBtn.disabled = false;
        downloadBtn.querySelector('span').textContent = 'Begin download';
      } else {
        statusLabel.textContent = 'Reconnecting...';
      }
      return;
    }

    if (data.status === 'downloading') {
      statusLabel.textContent = 'Retrieving source media...';
      updateProgress(data.progress);
    } else if (data.status === 'completed') {
      clearInterval(interval);
      statusLabel.textContent = 'Transfer complete';
      updateProgress(100);
      finalDownloadLink.href = data.fileUrl;
      finalDownloadLink.download = data.fileUrl.split('/').pop();
      finalDownloadLink.click();
      downloadBtn.disabled = false;
      downloadBtn.querySelector('span').textContent = 'Begin download';
      toast('Download completed. File transfer started.', 'success');
    } else if (data.status === 'failed') {
      clearInterval(interval);
      statusLabel.textContent = 'Transfer failed';
      updateProgress(0);
      showError(data.error || 'Failed to download video.');
      downloadBtn.disabled = false;
      downloadBtn.querySelector('span').textContent = 'Begin download';
    }
  }, pollInterval);
}
