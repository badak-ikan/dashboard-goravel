# Memasang API ke Internet

API publik berjalan sebagai instance terpisah dengan `API_ONLY=true`. Instance ini
hanya melayani `/api/*`. Halaman login dan dashboard tidak ada sama sekali di sana,
jadi tidak bisa dibuka orang luar.

## 0. Keputusan penting: di mana datanya?

Data (PostgreSQL `dashboard`) sekarang ada di komputermu. Server di internet tidak bisa
membaca database di komputermu. Pilih salah satu:

| Jalur | Cocok untuk | Catatan |
|---|---|---|
| **B. Tunnel dari komputermu** | Demo, uji coba | Gratis, cepat. Komputer harus menyala. Alamat berubah tiap dijalankan. |
| **A. VPS + domain** | Pemakaian sungguhan | Database dipindah ke VPS. Dashboard juga sebaiknya dijalankan di VPS supaya data tidak ada dua versi. |

## 1. Buat API key (untuk mitra)

Di PowerShell (satu kunci per mitra):

```powershell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [BitConverter]::ToString($b).Replace('-','').ToLower()
```

Hasilnya 64 karakter acak. Simpan di `.env`:

```
API_KEYS=mitra-a:KUNCI_PERTAMA,mitra-b:KUNCI_KEDUA
```

- Format `nama:kunci`, dipisah koma. Nama hanya untuk membedakan pemegang kunci.
- Kunci di bawah 24 karakter diabaikan.
- Mencabut akses: hapus kunci dari `.env`, lalu jalankan ulang aplikasi.
- Kunci hanya dibaca dari header `X-API-Key` (atau `Authorization: Bearer`), tidak dari alamat URL.
- Pakai kunci dari server mitra, jangan ditaruh di JavaScript browser.

Tes:

```cmd
curl -H "X-API-Key: KUNCI_PERTAMA" http://localhost:3001/api/v1/stok
```

## 2. Jalur B: tunnel sementara dari komputermu

1. Pasang cloudflared: `winget install Cloudflare.cloudflared` (lalu buka CMD baru).
2. CMD pertama, jalankan instance API di port 3001:

```cmd
cd C:\Users\Farid\goravel
set API_ONLY=true
set APP_HOST=127.0.0.1
set APP_PORT=3001
set API_KEYS=mitra:KUNCI_PERTAMA
go run .
```

   Cek `http://localhost:3001/`. Harus muncul JSON informasi API, bukan halaman login.
   Kalau yang muncul halaman login, pengaturan `set` tidak terbaca. Salin folder project
   ke folder baru dan ubah `.env`-nya (isi `API_ONLY=true`, `APP_PORT=3001`, `API_KEYS=...`).

3. CMD kedua:

```cmd
cloudflared tunnel --url http://localhost:3001
```

   Akan tercetak alamat `https://xxxx.trycloudflare.com`. Buka
   `https://xxxx.trycloudflare.com/api/v1/docs`.

Dashboard-mu di port 3000 tidak ikut terbuka, karena yang di-tunnel hanya port 3001.

## 3. Jalur A: VPS + domain (Ubuntu)

### 3.1 Siapkan domain
Buat DNS record **A**: `api.contohmu.com` mengarah ke IP VPS.

### 3.2 Build di Windows (untuk Linux)

```cmd
cd C:\Users\Farid\goravel
set CGO_ENABLED=0
set GOOS=linux
set GOARCH=amd64
go build -o goravel-api .
```

Tutup CMD itu setelahnya (supaya `GOOS=linux` tidak terbawa ke pekerjaan lain).

### 3.3 Upload ke VPS
Salin ke `/opt/goravel-api/`: file `goravel-api`, folder `resources`, folder `storage`, dan file `.env` produksi
(contoh: `deploy/env.api.example`). Jangan unggah `.git`, `tmp`, dan `storage/logs`.

```bash
sudo useradd --system --home /opt/goravel-api goravel
sudo chown -R goravel:goravel /opt/goravel-api
sudo chmod +x /opt/goravel-api/goravel-api
sudo chmod 600 /opt/goravel-api/.env
```

### 3.4 Database di VPS
Dari komputermu:

```cmd
"C:\Program Files\PostgreSQL\19\bin\pg_dump.exe" -U postgres -d dashboard -Fc -f dashboard.dump
```

Unggah `dashboard.dump` ke VPS lalu:

```bash
sudo apt install -y postgresql
sudo -u postgres createdb dashboard
sudo -u postgres pg_restore -d dashboard dashboard.dump
```

**Buat pengguna database khusus baca untuk API** (disarankan; API tidak pernah menulis data):

```sql
CREATE ROLE api_reader LOGIN PASSWORD 'GANTI_PASSWORD_KUAT';
GRANT CONNECT ON DATABASE dashboard TO api_reader;
GRANT USAGE ON SCHEMA public TO api_reader;
GRANT SELECT ON waste_masters, waste_stocks, warehouses TO api_reader;
```

Isi `DB_USERNAME=api_reader` dan `DB_PASSWORD=...` di `.env` API.

### 3.5 Jalankan sebagai layanan

```bash
sudo cp deploy/goravel-api.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now goravel-api
sudo systemctl status goravel-api
curl http://127.0.0.1:3001/
```

### 3.6 HTTPS lewat Caddy (otomatis, paling mudah)

```bash
sudo apt install -y caddy
sudo cp deploy/Caddyfile /etc/caddy/Caddyfile   # ganti api.contohmu.com dengan domainmu
sudo systemctl reload caddy
```

Alternatif Nginx: lihat `deploy/nginx-api.conf` lalu jalankan `sudo certbot --nginx -d api.contohmu.com`.

### 3.7 Firewall

```bash
sudo ufw allow OpenSSH
sudo ufw allow 80
sudo ufw allow 443
sudo ufw enable
```

Port 3001 tidak dibuka. Aplikasi hanya mendengarkan di `127.0.0.1`, jadi hanya proxy yang bisa menjangkaunya.

## 4. Pengaturan data yang terbuka

| Pengaturan `.env` | Arti |
|---|---|
| `API_KEYS=` | Daftar kunci mitra. Kosong berarti endpoint `/stok` dan `/gudang` selalu menolak. |
| `API_PUBLIC_PER_JENIS=false` | `false`: rincian per jenis di `/ringkasan` hanya untuk pemegang kunci. `true`: terbuka untuk publik. |
| `API_ONLY=true` | Instance hanya melayani `/api/*`. Wajib untuk instance yang dibuka ke internet. |

Yang tidak pernah dibuka lewat API: barang masuk dan keluar, transportasi, dokumen, dan akun pengguna.

## 5. Batas laju

- Tanpa kunci: 60 permintaan per menit per IP. Dengan kunci: 600 per menit per kunci.
- Pastikan proxy meneruskan IP asli pengunjung (Caddy dan contoh Nginx sudah diatur). Bila tidak,
  semua pengunjung terlihat berasal dari IP proxy dan akan berbagi satu batas.
- Nginx juga membatasi laju sebagai lapisan luar (`limit_req`).

## 6. Dashboard internal
Jangan buka dashboard (instance tanpa `API_ONLY`) ke internet tanpa perlindungan tambahan.
Cara aman: akses lewat VPN atau SSH tunnel (`ssh -L 3000:127.0.0.1:3000 user@vps`), atau batasi dengan allowlist IP.
