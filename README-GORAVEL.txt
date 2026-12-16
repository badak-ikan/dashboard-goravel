DASHBOARD BIRU UNTUK GORAVEL  (tahap 1: tampilan + data dari PostgreSQL, hanya baca)

ISI
  app/support/view.go                       ikon SVG + format angka/tanggal
  app/http/controllers/web_controller.go    dashboard + halaman daftar (stok, gudang, transportasi, mutasi, dokumen)
  routes/web.go                             rute (MENIMPA file lama; /users dan /products tetap ada)
  resources/views/*.tmpl                    template (sidebar, header, dashboard, list)
  public/images/logo-triatama.png           logo
  public/css/                               tempat app.css (salin dari proyek Laravel, lihat langkah 2)

LANGKAH
  1. Ekstrak zip ini ke C:\Users\Farid\goravel (pilih Replace).
  2. Salin CSS hasil build Laravel:
       dir /b /o-d C:\laragon\www\dashboard-laravel\public\build\assets\app-*.css
       copy C:\laragon\www\dashboard-laravel\public\build\assets\NAMA_FILE_TERATAS.css C:\Users\Farid\goravel\public\css\app.css
  3. Edit C:\Users\Farid\goravel\.env (lewat notepad), isi:
       APP_HOST=0.0.0.0
       APP_PORT=3000
       DB_CONNECTION=postgres
       DB_HOST=127.0.0.1
       DB_PORT=5432
       DB_DATABASE=dashboard
       DB_USERNAME=postgres
       DB_PASSWORD=(password PostgreSQL Anda)
  4. cd C:\Users\Farid\goravel
     go build ./...
     go run .
  5. Buka http://localhost:3000  (atau http://192.168.1.209:3000 dari perangkat lain).

PENTING
  Jangan menjalankan "artisan migrate" Goravel pada database "dashboard": tabel "migrations"
  milik Goravel bentrok dengan tabel "migrations" milik Laravel. Aplikasi ini hanya membaca.
