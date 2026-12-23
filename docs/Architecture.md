# Architecture

> Rancangan statis, belum diimplementasikan atau diuji. [Brief](../Technical%20Test%20-%20Backend%20Developer_Dikshatek.md) · [PRD](PRD.md) · [Schema](Schema.md)

## Arsitektur

### C4 level 1 — konteks

```mermaid
flowchart LR
  U[User / Admin] --> S[Sistem booking ruang]
```

### C4 level 2 — container

```mermaid
flowchart LR
  U[User / Admin] --> FE[React / Vite]
  FE --> API[API Go / Gin]
  API --> DB[(PostgreSQL)]
  W[Worker reminder / no-show] --> DB
```

API berlapis handler, service dan repository; PostgreSQL menjadi sumber kebenaran. Worker terpisah secara logis dan retry perlu aman. Notifikasi in-app tidak menjamin dibaca atau tepat waktu. Prototype FE adalah gambaran awal yang perlu disesuaikan backend final, bukan kontrak final.

## Kontrak API MVP

**Status: kontrak dan asumsi MVP disetujui user pada 20:19**, bukan klaim implementasi atau verifikasi. Butir yang secara eksplisit masih terbuka di bawah tetap belum ditentukan. Semua path ber-prefix `/api/v1`, JSON UTF-8, ID opaque string. Waktu pada wire memakai RFC 3339 dengan offset eksplisit; contoh UTC menggunakan `Z`. Respons sukses `{"data":...,"meta":...}`; `meta` boleh kosong. Daftar menggunakan `meta.next_cursor` (string atau `null`); query `limit` 1–100, default 20, dan `cursor` opsional. Urutan daftar stabil; cursor opaque. Respons perubahan mengembalikan representasi terbaru. `201` untuk create, `200` untuk operasi lain yang berhasil.

### Autentikasi dan akses

`POST /auth/login` menerima `{"username":"user1","password":"..."}` dan mengembalikan `data: {"access_token":"...","token_type":"Bearer","expires_in":3600}`. Selain login, kirim `Authorization: Bearer <token>`; masa token 3600 detik berlaku untuk kontrak MVP, bukan keputusan keamanan final. Kredensial salah menghasilkan `401`. User hanya mengakses/mengubah booking dan riwayatnya sendiri; admin dapat mengelola semuanya. Notifikasi hanya untuk penerima, termasuk admin; admin menerima event booking, cancel dan reschedule sebagai notifikasi miliknya sendiri. ID bukan bukti otorisasi.

| Metode dan path | Fungsi |
|---|---|
| POST `/auth/login` | Autentikasi |
| GET `/rooms` | Daftar/cari; `start` dan `end` opsional sebagai pasangan untuk ketersediaan, `limit`, `cursor`. Tanpa interval tampilkan juga ruang nonaktif. |
| POST `/rooms` | Admin: buat dengan `name`, `capacity`. |
| GET, PATCH `/rooms/{id}` | Detail; admin mengubah `name`, `capacity`, atau `inactive_period`. |
| GET `/bookings` | Booking milik user; admin dapat memfilter `owner_id`; `limit`, `cursor`. |
| POST `/bookings` | Buat multi-ruang, satu occurrence atau seri. |
| GET `/bookings/{id}` | Detail satu occurrence. |
| PATCH `/bookings/{id}` | Reschedule satu atau beberapa alokasi occurrence secara atomik. |
| POST `/bookings/{id}/cancel` | Batalkan alokasi terpilih atau semua alokasi occurrence. |
| POST `/bookings/{id}/check-in` | Check-in satu alokasi. |
| GET `/bookings/{id}/history` | Riwayat occurrence untuk pemilik/admin; `limit`, `cursor`. |
| GET `/notifications` | Daftar milik penerima; `limit`, `cursor`. |
| PATCH `/notifications/{id}` | Penerima menandai dibaca. |
| GET `/rooms/recommendations` | Rekomendasi untuk `booking_id`, `allocation_id`, `start`, `end`; pemilik/admin saja. Bukan reservasi. |

### Bentuk resource dan contoh

Contoh room: `{"id":"r1","name":"Anggrek","capacity":8,"inactive_period":null}`; periode nonaktif berbentuk `{"start":"2027-01-10T02:00:00Z","end":"2027-01-10T04:00:00Z"}`, dengan `end: null` untuk akhir belum diketahui. PATCH bersifat partial: field dihilangkan berarti tidak berubah, `inactive_period: null` menghapus periode. Waktu efektif ketika ada booking berjalan mengikuti asumsi MVP di bawah. Pencarian interval memakai $[start,end)$ dan tidak menganggap rekomendasi sebagai reservasi.

### Asumsi MVP untuk kontrak FE/BE

Asumsi berikut melengkapi keputusan bisnis dan disetujui untuk kontrak MVP. Waktu server menentukan seluruh batas. `start` harus sebelum `end`; alokasi yang sudah berakhir saat diterima ditolak dengan `422 VALIDATION_ERROR`. Respons occurrence memuat `status` agregat dan setiap alokasi memuat statusnya. `booked` berarti ada alokasi booked atau checked_in; jika tidak ada, `cancelled` berarti semuanya cancelled, `no_show` berarti semuanya no_show, dan `closed_mixed` berarti kombinasi cancelled/no_show. Status `inactive` tidak ditambahkan: nonaktif adalah keadaan ruang, bukan status alokasi; pembatalan akibat nonaktif tercatat pada riwayat. Alokasi checked_in tetap `checked_in` setelah selesai; waktu menentukan apakah masih berlangsung. Dengan demikian `booked` juga dapat menggambarkan occurrence yang sudah selesai dan tidak boleh dipakai sendiri sebagai indikator waktu.

Zona sistem dibaca saat membuat seri dan disimpan sebagai nama zona IANA; jika tidak tersedia atau tidak valid gunakan `UTC`. Seri yang sudah dibuat tetap memakai zona tersimpan meski zona sistem berubah. Untuk recurring, setiap start dan end input dikonversi ke zona seri, lalu tanggal lokal masing-masing digeser harian/mingguan dan waktu lokal dipertahankan. Offset input menunjukkan instant, bukan nama zona. Jika waktu lokal hasil ekspansi tidak ada atau ambigu karena DST, seluruh create ditolak `422 VALIDATION_ERROR`; tidak memilih offset diam-diam. Batas seri dihitung dengan tanggal lokal start occurrence pertama dan terakhir; setiap alokasi hasil ekspansi tetap harus memiliki start sebelum end.

Rekomendasi `GET /rooms/recommendations?booking_id=...&allocation_id=...&start=...&end=...` menggunakan interval usulan eksplisit, bukan mencari slot waktu alternatif. Periksa hak pemilik/admin dan kepemilikan alokasi dalam booking; hanya alokasi `booked` yang dapat di-reschedule. Kembalikan `data` sebagai array room berbentuk sama dengan `/rooms`, beserta pagination standar; kandidat mencakup ruang asal dan ruang lain yang tersedia untuk seluruh interval, urut `name` lalu `id` menaik. Saat memeriksa ruang asal, abaikan hanya alokasi yang sedang diubah; alokasi lain tetap diperhitungkan. Tidak ada filter kapasitas otomatis. Kandidat bukan reservasi, dan PATCH tetap memeriksa konflik secara atomik. Setelah reschedule berhasil, kirim notifikasi kepada pemilik dan admin; kegagalan tidak mengirim event keberhasilan.

Soft delete menyembunyikan resource dari daftar operasional tanpa menghapus riwayat atau notifikasi sebelum masa retensinya; resource yang dihapus tidak dapat diubah. Riwayat tetap tersedia bagi pemilik/admin selama retensinya. Pembersihan permanen riwayat setelah 90 hari sejak akhir terakhir occurrence, dan notifikasi setelah 90 hari sejak dibuat, berjalan hanya setelah backup yang mencakup data tersebut berhasil diverifikasi dapat dibaca; jika gagal atau belum ada bukti, tunda penghapusan dan catat kegagalan. Backup lokal di workspace tetap di-ignore Git; retensi 90 hari berlaku untuk data operasional, bukan janji penghapusan salinan backup. Kebijakan umur dan pemusnahan backup belum ditetapkan.

**Asumsi MVP — backup sebelum hapus permanen:** pekerjaan harian memilih data yang sudah melewati retensi, membuat snapshot PostgreSQL yang konsisten termasuk seluruh data kandidat, lalu melakukan restore ke database verifikasi terisolasi. Verifikasi memeriksa keberhasilan restore dan bahwa ID serta jumlah kandidat dalam hasil restore cocok dengan manifest kandidat; catat identitas backup, waktu snapshot, manifest dan hasil verifikasi sebagai bukti. Hanya kandidat yang tercakup oleh bukti sukses tersebut boleh dihapus permanen; data yang berubah atau menjadi kandidat setelah snapshot menunggu siklus berikutnya. Jika backup, restore, pencocokan, atau pencatatan bukti gagal, jangan hapus kandidat dan catat kegagalan. Backup tersimpan lokal di workspace dan di-ignore Git; umur penyimpanan dan pemusnahan backup **belum disetujui**, bukan keputusan user. Asumsi ini tidak menjadikan soft delete sebagai penghapusan permanen.

Contoh `POST /bookings`:

```json
{"allocations":[{"room_id":"r1","start":"2027-01-11T02:00:00Z","end":"2027-01-11T03:00:00Z"},{"room_id":"r2","start":"2027-01-11T02:00:00Z","end":"2027-01-11T03:00:00Z"}],"recurrence":{"frequency":"weekly","count":2}}
```

`recurrence` opsional; `frequency` adalah `daily` atau `weekly`, `count` termasuk occurrence pertama. Respons `201` berbentuk `{"data":{"series_id":"s1","occurrences":[{"id":"b1","owner_id":"u1","series_id":"s1","status":"booked","allocations":[{"id":"a1","room_id":"r1","start":"2027-01-11T02:00:00Z","end":"2027-01-11T03:00:00Z","status":"booked"}]}]},"meta":{}}`. Contoh dipersingkat: kembalikan **semua** occurrence dan alokasi yang dibuat. Tanpa recurrence, `series_id` bernilai `null` dan array berisi satu occurrence. Status alokasi `booked`, `checked_in`, `cancelled`, `no_show`; detail dan list memakai bentuk occurrence yang sama. Aturan zona dan agregasi mengikuti asumsi MVP di atas.

Contoh reschedule `PATCH /bookings/b1`: `{"allocations":[{"id":"a1","room_id":"r2","start":"2027-01-11T04:00:00Z","end":"2027-01-11T05:00:00Z"}]}`. Setiap item menyatakan keadaan baru lengkap untuk alokasi tersebut; alokasi yang tidak disebut tidak berubah. Room sama atau berbeda dapat dipilih manual; hasil rekomendasi hanya kandidat dan dicek ulang saat simpan. Konflik satu item menggagalkan seluruh perubahan. Edit/cancel hanya occurrence, bukan seri; perubahan tanggal tetap dalam batas seri awal.

Cancel: `POST /bookings/b1/cancel` dengan `{"allocation_ids":["a1"]}` atau `{"all":true}`; tepat satu pilihan wajib. Check-in: `POST /bookings/b1/check-in` dengan `{"allocation_id":"a1"}`; sukses dan retry sukses mengembalikan occurrence terbaru. **Asumsi MVP:** cancel alokasi yang sudah `cancelled` adalah no-op dan mengembalikan occurrence terbaru tanpa riwayat atau notifikasi duplikat. Pada pilihan campuran, alokasi yang sudah batal diabaikan; jika ada alokasi lain yang tidak boleh dibatalkan, seluruh permintaan gagal atomik dengan `409 INVALID_STATE`. Cancel maupun reschedule alokasi yang telah berakhir (`end <=` waktu server saat transaksi memutuskan) ditolak `409 INVALID_STATE`; pengecualian hanya cancel ulang yang sudah `cancelled`, termasuk setelah berakhir. Alokasi `no_show` tidak dapat dibatalkan atau di-reschedule; `all` menerapkan aturan yang sama ke semua alokasi. Retry cancel bukan jaminan idempotensi umum untuk endpoint lain.

Riwayat: `data` berupa array `{"id":"h1","booking_id":"b1","allocation_id":"a1","actor_id":"u1","action":"rescheduled","occurred_at":"2027-01-10T08:00:00Z","before":{},"after":{}}`; actor untuk aksi otomatis boleh `null`. Notifikasi: array `{"id":"n1","type":"booking","booking_id":"b1","allocation_id":null,"created_at":"2027-01-10T08:00:00Z","read_at":null}`. `PATCH /notifications/n1` menerima `{"read":true}` dan mengembalikan notifikasi terbaru. Nilai `type` lain dan granularitas penerima admin masih usulan/terbuka. Reminder dan perubahan terjadi asinkron; polling daftar tidak menjamin waktu pengiriman.

### Error dan konkurensi

Error konsisten: `{"error":{"code":"BOOKING_CONFLICT","message":"Room unavailable","details":{"allocation_ids":["a1"]}}}`. `400 INVALID_REQUEST` untuk JSON/format/query salah; `401 UNAUTHENTICATED`; `403 FORBIDDEN`; `404 NOT_FOUND`; `409 BOOKING_CONFLICT` untuk ketersediaan berubah atau bentrok, `409 INVALID_STATE` untuk transisi tidak valid; `422 VALIDATION_ERROR` untuk aturan input/batas bisnis; `500 INTERNAL_ERROR` tanpa rincian internal. `details` adalah object dan boleh kosong. Prioritas otorisasi/penyembunyian resource dan bentuk detail validasi perlu disepakati.

Asumsi MVP idempotency: `Idempotency-Key` wajib pada `POST /bookings`, opaque string 1–128 karakter, scoped ke user dan endpoint. Simpan key selama 24 jam sejak penerimaan pertama; setelah kedaluwarsa key dapat digunakan kembali dan retry lama dapat membuat booking baru. Bandingkan payload JSON secara struktural setelah parsing: urutan properti objek diabaikan, urutan array dan nilai tetap signifikan. Payload berbeda dengan key aktif menghasilkan `409 IDEMPOTENCY_KEY_REUSED`. Request sama yang masih diproses mendapat `409 IDEMPOTENCY_IN_PROGRESS` dan dapat retry dengan key serta payload yang sama; setelah transaksi sukses, retry mendapat status dan body sukses semula. Simpan hasil sukses dan booking secara atomik; bila transaksi gagal atau rollback, lepaskan klaim key sehingga retry dapat mencoba lagi. Validasi/otorisasi gagal tidak menyimpan hasil. Klaim yang ditinggalkan proses gagal harus dipulihkan setelah transaksi dipastikan rollback; jangan membuka klaim ketika hasil commit masih belum diketahui. Tidak memperluas jaminan idempotensi ke endpoint lain, kecuali perilaku cancel dan retry check-in yang dinyatakan di sini.

Pembuatan banyak ruang dan occurrence seri direncanakan atomik; constraint database adalah penjaga akhir terhadap konflik paralel. Booking masa lalu dilarang; booking sedang berlangsung hanya diterima sebelum 15 menit sejak mulai, tepat 15 menit ditolak. Alokasi yang sudah berakhir ditolak sesuai asumsi MVP di atas. Recurring harian/mingguan maksimal 90 occurrence dan occurrence terakhir maksimal 90 hari sejak tanggal pertama berdasarkan selisih tanggal kalender lokal; tepat 90 hari diterima. Edit/cancel seri hanya per occurrence untuk MVP, dan edit tetap dalam batas 90 hari seri awal.

**Keputusan zona:** aplikasi membaca zona sistem tempat berjalan; fallback UTC jika tidak tersedia. Penguncian zona seri dan penolakan waktu DST ambigu/tidak ada adalah asumsi MVP di atas.

Check-in per ruang dibuka 15 menit sebelum mulai; deadline no-show adalah 15 menit setelah mulai atau saat berakhir jika durasi lebih pendek, hanya melepas ruang terkait. Check-in tepat pada deadline ditolak; retry check-in yang berhasil mengembalikan status yang sama. Reminder 15 menit sebelum mulai. Penyelesaian race secara atomik dengan waktu server tetap usulan, belum disetujui.

Ruang nonaktif tetap terlihat; interval booking dan nonaktif $[start,end)$. Akhir diketahui: booking terdampak tetap aktif, user dinotifikasi dan dapat reschedule; notifikasi juga untuk booking mulai sampai 15 menit setelah akhir. Akhir tidak diketahui: hanya alokasi terdampak dibatalkan; alokasi batal tetap batal jika akhir kemudian diketahui. Nonaktif ruang sedang dipakai berlaku setelah booking berjalan selesai. Agregasi status mengikuti asumsi MVP di atas.

**Asumsi MVP — waktu efektif nonaktif:** pada transaksi penonaktifan, jika interval yang diminta mulai sebelum akhir alokasi yang sedang berlangsung (`start <=` waktu server `< end` dan status `booked` atau `checked_in`), geser awal efektif ke akhir alokasi tersebut; jika tidak, gunakan awal yang diminta. Simpan dan tampilkan awal efektif sebagai `inactive_period.start`; akhir tetap seperti diminta. Jika akhir diketahui dan tidak lebih besar dari awal efektif, tolak perubahan `422 VALIDATION_ERROR`, tanpa efek samping. Tentukan alokasi terdampak dan notifikasi dari interval efektif, bukan awal yang diminta; booking berjalan tidak dibatalkan. Periksa dan terapkan perubahan secara atomik terhadap booking bersamaan agar tidak ada celah antara penentuan awal dan penyimpanan.

## NFR dan operasional

- Integritas tanpa double-booking dan transaksi atomik prioritas; target skala, ketersediaan dan latensi worker belum ditentukan. Event dan perubahan direncanakan atomik; pengiriman dapat tertunda.
- Soft delete, retensi dan verifikasi backup mengikuti asumsi MVP di atas; umur dan pemusnahan backup belum disetujui.
- Autentikasi, otorisasi, password hash dan konfigurasi aman direncanakan; detail token dan TLS belum final. Migrasi dan seed diperlukan.
- README wajib menjelaskan lokal dan Docker; Compose satu perintah adalah target brief, CI/CD bonus. Kompatibilitas Docker/Podman belum diverifikasi.
- Idempotency booking dan observabilitas worker adalah dua ide tambahan target; metrik dan operasi observabilitas belum final.

## Trade-off dan opsi

- **Worker dalam proses API:** sederhana, tetapi berbagi resource dan lifecycle. **Worker terpisah:** dapat diskalakan independen, tetapi menambah operasional. Rekomendasi awal: pemisahan logis; deployment belum diputuskan.
- **Constraint database:** melindungi terhadap race tetapi menambah kompleksitas migrasi. **Pemeriksaan aplikasi saja:** lebih sederhana tetapi tidak cukup terhadap race. Rekomendasi: constraint sebagai penjaga akhir.
- Cache dan broker dapat ditunda hingga ada kebutuhan terukur; target throughput tidak diasumsikan.

## Pemeriksaan yang direncanakan

Uji batas booking dan check-in/no-show termasuk retry, selisih 90 hari kalender lokal, konflik paralel, rollback ruang/seri, edit dalam batas seri awal, cancel sebagian/semua, reschedule per ruang dan otorisasi, rekomendasi dan pilihan manual, nonaktif termasuk booking berjalan dan pembatalan permanen, agregasi status, isolasi notifikasi, retensi/backup, zona sistem dan fallback UTC serta DST setelah klarifikasi, migrasi, seed dan Compose. Ini rencana, bukan hasil uji.
