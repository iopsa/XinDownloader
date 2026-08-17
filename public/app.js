const searchBtn = document.getElementById('search-btn');
  const urlInput = document.getElementById('url-input');
  const errorBox = document.getElementById('error-box');
  const infoCard = document.getElementById('info-card');
  const videoThumb = document.getElementById('video-thumb');
  const videoTitle = document.getElementById('video-title');
  const videoAuthor = document.getElementById('video-author');
  const formatSelect = document.getElementById('format-select');
  const downloadBtn = document.getElementById('download-btn');
  const progressContainer = document.getElementById('progress-container');
  const progressBar = document.getElementById('progress-bar');
  const statusLabel = document.getElementById('status-label');
  const statusPercent = document.getElementById('status-percent');
  const finalDownloadLink = document.getElementById('final-download-link');

  const dropdownTrigger = document.getElementById('dropdown-trigger');
  const dropdownMenu = document.getElementById('dropdown-menu');
  const customDropdown = document.getElementById('custom-dropdown');

  let currentUrl = '';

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
      success: '<svg class="glass-toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"><path stroke-linecap="round" stroke-linejoin="round" d="M9 12.75L11.25 15 15 9.75M21 12a9 9 0 11-18 0 9 9 0 0118 0z"/></svg>',
      error: '<svg class="glass-toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"><path stroke-linecap="round" stroke-linejoin="round" d="M12 9v3.75m0 3.75h.008v.008H12V16.5zm9-4.5a9 9 0 11-18 0 9 9 0 0118 0z"/></svg>',
      info: '<svg class="glass-toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"><path stroke-linecap="round" stroke-linejoin="round" d="M11.25 11.25h.008v.008H11.25v-.008zM12 15.75h.008v.008H12v-.008zM12 6.75a.75.75 0 100 1.5.75.75 0 000-1.5z"/><path stroke-linecap="round" stroke-linejoin="round" d="M21 12a9 9 0 11-18 0 9 9 0 0118 0z"/></svg>'
    };
    el.innerHTML = `${icons[type] || icons.info}<div class="glass-toast-body"></div><button class="glass-toast-close" type="button" aria-label="Close">×</button>`;
    el.querySelector('.glass-toast-body').textContent = message;
    container.appendChild(el);
    requestAnimationFrame(() => el.classList.add('show'));
    const remove = () => {
      el.classList.add('hide');
      el.classList.remove('show');
      setTimeout(() => el.remove(), 220);
    };
    el.querySelector('.glass-toast-close').addEventListener('click', remove);
    setTimeout(remove, duration);
  }

  function showError(message) {
    if (errorBox) {
      errorBox.textContent = message;
      errorBox.style.display = 'block';
    }
    toast(message, 'error');
  }

  dropdownTrigger.addEventListener('click', (e) => {
    e.stopPropagation();
    dropdownMenu.classList.toggle('show');
    dropdownTrigger.classList.toggle('open');
  });

  document.addEventListener('click', () => {
    dropdownMenu.classList.remove('show');
    dropdownTrigger.classList.remove('open');
  });

  function updateCustomDropdownUI() {
    dropdownMenu.innerHTML = '';
    const options = Array.from(formatSelect.options);
    
    options.forEach(opt => {
      const item = document.createElement('div');
      item.className = 'dropdown-item';
      if (opt.value === formatSelect.value) {
        item.classList.add('active');
        dropdownTrigger.textContent = opt.textContent;
      }
      item.textContent = opt.textContent;
        item.setAttribute('data-value', opt.value);
        item.addEventListener('click', () => {
        formatSelect.value = opt.value;
        dropdownTrigger.textContent = opt.textContent;
        
        dropdownMenu.querySelectorAll('.dropdown-item').forEach(i => i.classList.remove('active'));
        item.classList.add('active');
      });
      dropdownMenu.appendChild(item);
    });
  }

  updateCustomDropdownUI();

  searchBtn.addEventListener('click', async () => {
    const url = urlInput.value.trim();
    if (!url) return;

    searchBtn.disabled = true;
    searchBtn.textContent = 'Checking...';
    errorBox.style.display = 'none';
    progressContainer.style.display = 'none';
    finalDownloadLink.style.display = 'none';
    urlInput.value = '';
    formatSelect.value = 'mp3';
    updateCustomDropdownUI();

    if (infoCard.style.display === 'flex') {
      infoCard.style.transition = 'opacity 0.3s ease';
      infoCard.style.opacity = '0';
      await new Promise(r => setTimeout(r, 300));
    }
    infoCard.style.display = 'none';
    infoCard.style.opacity = '1';

    try {
      const response = await fetch('/api/info', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url })
      });

      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Failed to retrieve video info');

      currentUrl = url;
      videoTitle.textContent = data.title;
      videoAuthor.textContent = data.uploader || 'Unknown';
      videoThumb.src = data.thumbnail ? `/api/thumb?url=${encodeURIComponent(data.thumbnail)}` : "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='120' height='90'%3E%3Crect width='120' height='90' fill='%23222'/%3E%3Ctext x='50%25' y='50%25' fill='%23888' font-size='12' text-anchor='middle' dominant-baseline='middle'%3ENo Image%3C/text%3E%3C/svg%3E";

      formatSelect.innerHTML = `
        <option value="best">Best Quality (Auto MP4)</option>
        <option value="mp3" selected>Audio Only (MP3)</option>
      `;

      if (data.formats && data.formats.length) {
        data.formats.forEach(f => {
          const sizeStr = f.filesize ? ` (${(f.filesize / (1024 * 1024)).toFixed(1)} MB)` : '';
          const opt = document.createElement('option');
          opt.value = f.format_id;
          opt.textContent = `${f.resolution} [${f.ext}]${sizeStr}`;
          formatSelect.appendChild(opt);
        });
      }

      formatSelect.value = 'mp3';
      updateCustomDropdownUI();

      infoCard.style.opacity = '0';
      infoCard.style.transition = 'opacity 0.3s ease';
      infoCard.style.display = 'flex';
      requestAnimationFrame(() => { infoCard.style.opacity = '1'; });
    } catch (err) {
      showError(err.message);
    } finally {
      searchBtn.disabled = false;
      searchBtn.textContent = 'Check';
    }
  });

  downloadBtn.addEventListener('click', async () => {
    const format = formatSelect.value;
    const selectedOption = formatSelect.options[formatSelect.selectedIndex];
    let resolution = 'best';
    if (selectedOption && format !== 'best' && format !== 'mp3') {
      const match = selectedOption.textContent.match(/^([^\s]+)/);
      if (match) resolution = match[1];
    }

    downloadBtn.disabled = true;
    progressContainer.style.display = 'flex';
    progressBar.style.width = '0%';
    statusPercent.textContent = '0%';
    statusLabel.textContent = 'Starting download...';
    finalDownloadLink.style.display = 'none';

    try {
      const response = await fetch('/api/download', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: currentUrl, format, resolution })
      });

      const data = await response.json();
      if (!response.ok) throw new Error(data.error || 'Failed to start download');

      const jobId = data.jobId;
      pollStatus(jobId);
    } catch (err) {
      showError(err.message);
      downloadBtn.disabled = false;
    }
  });

  function pollStatus(jobId) {
    const interval = setInterval(async () => {
      try {
        const response = await fetch(`/api/status/${jobId}`);
        const data = await response.json();

        if (data.status === 'downloading') {
          statusLabel.textContent = 'Downloading from platform...';
          progressBar.style.width = `${data.progress}%`;
          statusPercent.textContent = `${Math.round(data.progress)}%`;
        } else if (data.status === 'completed') {
          clearInterval(interval);
          statusLabel.textContent = 'Completed!';
          progressBar.style.width = '100%';
          statusPercent.textContent = '100%';
          
          finalDownloadLink.href = data.fileUrl;
          finalDownloadLink.download = data.fileUrl.split('/').pop();
          finalDownloadLink.click();
          downloadBtn.disabled = false;
          toast('Download completed!', 'success');
        } else if (data.status === 'failed') {
          clearInterval(interval);
          statusLabel.textContent = 'Failed!';
          progressBar.style.width = '0%';
          statusPercent.textContent = '0%';
          showError(data.error || 'Failed to download video.');
          downloadBtn.disabled = false;
        }
      } catch (err) {
        clearInterval(interval);
        statusLabel.textContent = 'Connection error!';
        showError('Connection error while checking download status.');
        downloadBtn.disabled = false;
      }
    }, 1000);
  }
