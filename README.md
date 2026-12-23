# Meeting Room Booking

Backend Go dan PostgreSQL untuk pemesanan ruang, dengan frontend React opsional. Implementasi mencakup migrasi, seed, API, dan worker dalam proses API. Dokumen rancangan di `docs/` dapat memuat usulan yang belum diimplementasikan; kode adalah rujukan implementasi.

## Setup lokal

Prasyarat: Go 1.21 atau lebih baru, Node.js 20, npm, dan PostgreSQL yang tersedia secara terpisah. Pengguna database harus dapat membuat ekstensi `pgcrypto` dan `btree_gist`. Jangan commit kredensial atau gunakan akun seed untuk produksi.

Di PowerShell, dari direktori `backend`, atur `DATABASE_URL` ke database lokal dan `SEED_PASSWORD` ke password lokal minimal 12 karakter melalui environment. Jalankan:

```powershell
go run ./cmd/setup migrate
go run ./cmd/setup seed
go run ./cmd/api
```

Seed juga menjalankan migrasi; ia menambahkan `user1`, `admin1`, dan dua ruang jika belum ada. Kedua akun memakai `SEED_PASSWORD` saat pertama dibuat; seed ulang tidak mereset password. API tidak menjalankan migrasi otomatis dan mendengarkan pada `:8080` secara default; `LISTEN_ADDR` dapat mengubah alamatnya.

Untuk frontend, dari direktori `frontend` jalankan `npm ci`, lalu `npm run dev`. Jika diperlukan, salin `frontend/.env.example` ke `.env.local` dan atur `VITE_API_BASE_URL` sebagai prefix API lengkap. Default `/api/v1` menggunakan origin frontend; jika API berada pada origin lain, CORS harus diizinkan oleh API atau gunakan reverse proxy. Jangan taruh kredensial pada variabel `VITE_` karena disertakan dalam bundle browser.

## Docker Compose / deployment lokal

Salin `.env.example` di root menjadi `.env`, kemudian isi sendiri `POSTGRES_PASSWORD`, `DATABASE_URL`, dan `SEED_PASSWORD`. Untuk Compose, URL menggunakan host `db`, misalnya pola `postgres://meetingroom:<password-terkode>@db:5432/meetingroom?sslmode=disable`. Password harus sama dengan `POSTGRES_PASSWORD` dan karakter khusus dalam URL harus di-percent-encode. Jangan commit `.env`.

Pilih Docker dengan Compose atau Podman dengan penyedia Compose yang kompatibel, dan pastikan daemon/machine tersedia. Atur `SEED_PASSWORD` melalui environment proses secara privat (minimal 12 karakter); nilai environment ini mengesampingkan nilai di `.env`. Jangan memasukkan password langsung dalam perintah atau riwayat shell. Contoh PowerShell meminta input tanpa menampilkannya:

```powershell
$secret = Read-Host 'Seed password' -AsSecureString
$ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secret)
try { $env:SEED_PASSWORD = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr) }
finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
try { .\deploy.ps1 -Provider podman } finally { Remove-Item Env:SEED_PASSWORD -ErrorAction SilentlyContinue }
```

Linux/macOS (input tidak ditampilkan):

```sh
printf 'Seed password: ' >&2
stty -echo; IFS= read -r SEED_PASSWORD; stty echo; printf '\n' >&2
export SEED_PASSWORD
sh ./deploy.sh podman
unset SEED_PASSWORD
```

Ganti `podman` dengan `docker` untuk Docker. Script memvalidasi provider, Compose, password seed, dan konfigurasi sebelum menjalankan `compose up --build -d`. Perintah ini dapat membuat atau mengganti container yang sudah ada; tinjau dampaknya sebelum menjalankan. Script tidak menghapus volume. Variabel environment Compose dapat mengesampingkan `.env`; pastikan kredensial yang efektif konsisten. Diagnostik konfigurasi disembunyikan agar nilai rahasia tidak tercetak.

Buka `http://localhost:8080`. Compose menunggu PostgreSQL sehat, menjalankan migrasi dan seed melalui service `setup`, lalu menjalankan API dan frontend; Nginx meneruskan `/api/` ke API. Hentikan dengan `docker compose stop`. Data disimpan dalam volume `meetingroom-db`; jangan gunakan `down -v` jika data harus dipertahankan. Mengubah password di `.env` tidak mengubah password database pada volume yang sudah ada.

Konfigurasi ini untuk evaluasi lokal, bukan deployment produksi. Build, runtime, urutan dependensi, dan kompatibilitas Docker Compose belum diverifikasi dalam pekerjaan dokumentasi ini. Backup, restore terverifikasi, dan pembersihan berdasarkan retensi **belum tersedia**; kebijakan umur dan pemusnahan backup juga belum ditetapkan. Volume bukan backup.

## API

Prefix seluruh route adalah `/api/v1`. Login menerima JSON `username` dan `password` dan mengembalikan bearer token; gunakan `Authorization: Bearer <token>` untuk route terlindung. Pembuatan booking memerlukan header `Idempotency-Key`. Daftar ini mengikuti route pada `backend/api/server.go`; detail validasi dan payload terdapat pada handler terkait.

| Metode | Path | Fungsi |
|---|---|---|
| POST | `/auth/login` | Login |
| GET | `/rooms` | Daftar ruang |
| POST | `/rooms` | Buat ruang |
| GET | `/rooms/recommendations` | Rekomendasi ruang |
| GET | `/rooms/:id` | Detail ruang |
| PATCH | `/rooms/:id` | Ubah ruang |
| POST | `/bookings` | Buat booking |
| GET | `/bookings` | Daftar booking |
| GET | `/bookings/:id` | Detail booking |
| PATCH | `/bookings/:id` | Reschedule booking |
| GET | `/bookings/:id/history` | Riwayat booking |
| POST | `/bookings/:id/cancel` | Batalkan booking |
| POST | `/bookings/:id/check-in` | Check-in |
| GET | `/notifications` | Daftar notifikasi |
| PATCH | `/notifications/:id` | Tandai notifikasi dibaca |

## Pengujian dan build

Dari `backend`:

```powershell
go test ./...
```

Tes integrasi PostgreSQL dilewati jika `QA_TEST_DB_PASSWORD` tidak diatur. Jika hendak dijalankan secara terpisah, tes membutuhkan database **khusus yang awalnya kosong** di `127.0.0.1:35215`, database dan user `meetingroom_test`, dengan password diberikan melalui `QA_TEST_DB_PASSWORD`. Tes menerapkan migrasi dan menulis fixture; jangan arahkan ke database berisi data. Jalankan dari `backend`:

```powershell
go test ./api -run '^TestBookingPostgresIntegration$' -v
```

Frontend menyediakan `npm run build` dari direktori `frontend`; tidak ada script test di `frontend/package.json`. Tidak ada tes, build, instalasi package, atau database yang dijalankan untuk pembaruan README ini. Perintah di atas bukan klaim hasil lulus.

## Ide tambahan

- **Idempotensi pembuatan booking:** header `Idempotency-Key` membantu mencegah booking ganda akibat retry; implementasi menyimpan hasil dan membatasi penggunaan ulang key dengan payload berbeda.
- **Observabilitas worker:** worker mencatat jumlah booking, reminder, no-show, error, lag maksimum, dan durasi setiap siklus untuk membantu investigasi keterlambatan. Dashboard dan alert belum tersedia.

## Library dan komponen

- Backend: [Gin](https://github.com/gin-gonic/gin) untuk HTTP dan [pgx](https://github.com/jackc/pgx) untuk PostgreSQL; versi dan seluruh dependensi transitif tercantum di `backend/go.mod` dan `backend/go.sum`.
- Frontend: React, React DOM, dan Vite; versi dan dependensi transitif tercantum di `frontend/package.json` dan `frontend/package-lock.json`.
- Container: PostgreSQL, Nginx, serta image Go, Node.js dan Alpine; versi tercantum di Compose dan Dockerfile.

## Penggunaan AI

AI digunakan untuk membantu menyusun dan memisahkan dokumentasi rancangan berdasarkan brief dan dokumen pra-implementasi. Penggunaan AI dalam implementasi tidak didokumentasikan di sini; pembuat tetap bertanggung jawab memahami dan dapat mengubah kode.

## Dokumentasi

- [PRD](docs/PRD.md) — kebutuhan dan keputusan terbuka.
- [Architecture](docs/Architecture.md) — rancangan, trade-off, operasi, dan kontrak usulan.
- [Schema](docs/Schema.md) — rancangan database dan transaksi.
- [Indeks pra-implementasi](docs/pra-implementasi.md).
- [Backend](backend/README.md) dan [frontend](frontend/README.md) — catatan setup masing-masing.
