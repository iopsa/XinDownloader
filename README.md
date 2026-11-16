# XinDownloader

**XinDownloader** ini adalah sebuah situs untuk mengunduh (download) video yang bisa dipasang di server sendiri.
Cara memakainya sangat sederhana: buka situsnya → **tempel (paste) link video** → lihat hasil pemindaian → pilih format → klik tombol download.

Bisa dipakai untuk tautan dari **YouTube, TikTok, Facebook, Twitter/X, Reddit, dan situs lainnya** —
selama link tersebut masih didukung oleh mesin pengunduhnya ([yt-dlp](https://github.com/yt-dlp/yt-dlp)) yang terpasang di server.

> **PENTING:** Gunakan dengan bijak. Hanya unduh video yang memang berhak Anda unduh,
> dan hormati hak cipta pembuatnya. Pemilik server bertanggung jawab atas cara pemakaiannya.

---

## Yang bisa dilakukan

- **Pindai link video** — menampilkan judul, durasi, gambar kecil (thumbnail), dan daftar pilihan format.
- **Unduh video (MP4) atau musik (MP3)** — pilih "Best Quality", kualitas tertentu (misalnya 1080p), atau audio saja.
- **Video vertikal tetap kualitas terbaik** — TikTok, YouTube Shorts, Reels, dan FB Reels tidak turun kualitas.
- **Otomatis dirapikan** — file hasil unduhan di server **terhapus sendiri setelah 5 menit**, jadi simpan file segera!

---

## Yang harus ada di server

Semuanya gratis. Perintah pemasangannya ada di bawah:

1. **Go 1.24+** — hanya untuk **membangun** aplikasi sekali saja (hasilnya satu file binary ~10 MB)
2. **Node.js 18+** — masih dipakai oleh yt-dlp sebagai mesin JavaScript
3. **yt-dlp** + ekstra `curl-cffi` — mesin pengunduh video (ekstra ini wajib agar TikTok/Facebook bisa dibaca)
4. **ffmpeg** — alat untuk membuat MP3 dan menyatukan video + audio
5. **PM2** — supaya situs tetap menyala dan otomatis menyala kembali saat server dimatikan/hidupkan
6. **Git** — untuk mengambil kode dari GitHub (biasanya sudah ada)

> Panduan ini ditulis untuk **Ubuntu/Debian**. Untuk sistem operasi server lain, bagian `apt` saja yang diganti.

---

## Cara Install di Server (tinggal copas, satu per satu)

### Langkah 1 — Masuk ke server

```bash
ssh root@IP-SERVER-ANDA
```

### Langkah 2 — Pasang Node.js dan Git

```bash
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt install -y nodejs git
node -v
```

Jika muncul tulisan `v22.x`, berarti berhasil.

### Langkah 3 — Pasang Go (sekali saja, untuk membangun)

Untuk server dengan prosesor biasa (amd64):

```bash
curl -fsSL https://go.dev/dl/go1.24.4.linux-amd64.tar.gz | sudo tar -C /usr/local -xzf -
echo 'export PATH=$PATH:/usr/local/go/bin' | sudo tee /etc/profile.d/go.sh
source /etc/profile.d/go.sh
go version
```

Jika server pakai ARM (misalnya Raspberry Pi / VPS ARM), ganti `amd64` dengan `arm64` pada nama file di atas.

### Langkah 4 — Ambil kode aplikasi

Repo git-nya masih bernama `xinu-downloader` (nama produk: **XinDownloader**) dan bersifat privat. Ambil dari mirror mana pun yang bisa Anda akses — akun GitHub `x-inu` sedang ditangguhkan, jadi kalau GitHub tidak bisa dibuka, gunakan Codeberg/GitLab/Gitea:

```bash
sudo mkdir -p /home/downloader
sudo chown -R $USER /home/downloader
git clone https://codeberg.org/x-inu/xinu-downloader.git /home/downloader
cd /home/downloader
```

URL alternatif:

- GitLab: `https://gitlab.com/Xinu/xinu-downloader.git`
- Gitea: `https://gitea.com/xinu/xinu-downloader.git`
- GitHub (bila akun sudah pulih): `https://github.com/x-inu/xinu-downloader.git`

> Siapkan token atau SSH key untuk host yang Anda pilih.

### Langkah 5 — Bangun aplikasi

```bash
CGO_ENABLED=0 go build -o xindownloader .
ls -la xindownloader
```

Jika muncul file `xindownloader` (ukurannya sekitar 10 MB), berarti berhasil.

> `CGO_ENABLED=0` menghasilkan binary statis murni: aman disalin ke server Linux apa pun tanpa mengutak-atik library sistem.

### Langkah 6 — Pasang ffmpeg

```bash
sudo apt update && sudo apt install -y ffmpeg
```

### Langkah 7 — Pasang yt-dlp beserta ekstra TikTok/Facebook

> Kalau muncul error soal `--break-system-packages` tidak dikenal, hapus tulisan itu lalu jalankan ulang.

```bash
sudo python3 -m pip install -U "yt-dlp[curl-cffi]" --break-system-packages
yt-dlp --version
```

**Catatan penting:** jalankan ulang perintah ini **sekitar setiap 1–2 bulan**.
Situs-situs video sering mengubah sistemnya; kalau yt-dlp sudah lama tidak di-update,
link dari TikTok/Facebook bisa mulai tidak terbaca.

### Langkah 8 — Coba jalankan sekali

```bash
PORT=3005 ./xindownloader
```

Jika muncul `XinDownloader server running at http://localhost:3005`, artinya berhasil.
Buka `http://IP-SERVER:3005` di browser untuk mencoba. Untuk menghentikannya kembali, tekan `Ctrl + C`.

> Kalau halaman tidak terbuka dari luar server, port-nya mungkin tertutup: `sudo ufw allow 3005`.

### Langkah 9 — Jalankan secara permanen dengan PM2

```bash
sudo npm install -g pm2
pm2 start ecosystem.config.js
pm2 save
pm2 startup
```

Perintah `pm2 startup` akan menampilkan satu perintah panjang — **salin lalu tempelkan dan jalankan**.
Jalankan `pm2 list` dan pastikan statusnya `online`. Selesai — situs akan menyala kembali sendiri setelah server dinyalakan ulang.

Untuk melihat log (misalnya saat ingin tahu penyebab error):

```bash
pm2 logs xindownloader --lines 50
```

---

## Cara memperbarui aplikasi

Saat ada kode baru:

```bash
cd /home/downloader
git pull
CGO_ENABLED=0 go build -o xindownloader .
pm2 restart xindownloader
```

Saat ingin memperbarui mesin pengunduh yt-dlp:

```bash
sudo python3 -m pip install -U "yt-dlp[curl-cffi]" --break-system-packages
pm2 restart xindownloader
```

---

## Batas-batas yang berlaku

Batas ini mencegah server disalahgunakan. Angkanya bisa diubah di bagian atas `config.go`.

| Batas | Nilai bawaan | Artinya |
|---|---|---|
| Pemindaian link + klik unduh | 15 kali/menit/alamat IP | Jika sering klik, tunggu maksimal 1 menit |
| Unduhan serentak | 2 file sekaligus per IP | Menjaga server agar tidak berat |
| Kuota harian | 30 unduhan per IP | Cukup untuk pemakaian pribadi |
| Kualitas maksimal | 1080p (diukur dari sisi pendek) | Menghemat ruang & bandwidth |
| Ukuran file | maksimal 2 GB | Supaya tidak membebani bandwidth server |
| Penyimpanan file hasil | dihapus 5 menit setelah selesai | Jadi unduh dan simpan dengan cepat |
| Video yang butuh login (FB privat, IG) | Tidak didukung | Butuh cookie akun — sengaja tidak diaktifkan |

---

## Kalau ada masalah

| Keluhan | Kemungkinan penyebab | Solusinya |
|---|---|---|
| Klik download muncul "Too many requests" | Terlalu banyak aktivitas dalam 1 menit | Tunggu 1 menit, lalu coba lagi |
| TikTok/Facebook tidak bisa dibaca | yt-dlp sudah lama | Ulangi Langkah 7 + `pm2 restart xindownloader` |
| Download batal di tengah jalan | Server sempat di-restart | Coba unduh lagi |
| File hasil tidak bisa diunduh | Sudah melewati 5 menit di server | Unduh ulang dan simpan lebih cepat |
| Ada masalah lain | Berbagai kemungkinan | Buka log untuk melihat penyebabnya: `pm2 logs xindownloader --lines 50` |

---

## Info ringkas untuk yang paham teknis

- **Struktur:** server ditulis dalam **Go** (`main.go`, `handlers.go`, `jobs.go`, `ratelimit.go`, `ssrf.go`, `security.go`, `util.go`, `config.go`), tampilan web di `public/` (HTML/CSS/JS polos, tanpa framework), `ecosystem.config.js` (PM2, nama `xindownloader`, port `3005`).
- **Versi:** `v0.1.0` — rilis pertama berbasis Go (single binary pengganti versi Node).
- **Build:** `go build -o xindownloader .` (satu binary statis, tanpa dependensi eksternal). Uji: `go test ./...`.
- **API:** `POST /api/info` (pindai) · `POST /api/download` (mulai unduhan → `jobId`, boleh kirim `orientation`: `portrait`/`landscape`) · `GET /api/status/:jobId` (progres) · `GET /api/thumb` (thumbnail via server).
- **Keamanan:** security headers setara helmet, pengaman SSRF (DNS di-resolve, IP privat ditolak), rate-limit terpisah (`/api/info` + `/api/download` 15/menit, `/api/status` 150/menit, `/api/thumb` 60/menit), kuota per IP, cap 1080p & 2 GB, job TTL 10 menit, cleanup file setiap 30 detik.
- **yt-dlp dipanggil dengan:** `--retries 5 --fragment-retries 10 --socket-timeout 30`, pilihan format sadar-orientasi, dan template nama file `%(title).150B` (judul panjang otomatis dipotong).
