# Schema

> Rancangan konseptual statis; belum ada migrasi atau implementasi. [PRD](PRD.md) · [Architecture](Architecture.md)

## Model usulan

- `users`, `rooms` dan periode nonaktif dengan awal dan akhir opsional; ruang nonaktif tetap terlihat.
- `booking_series` menyimpan aturan dan zona; `bookings` menyimpan pemilik dan occurrence, dengan relasi seri opsional. Alokasi per ruang menyimpan jadwal dan status sendiri agar cancel, check-in, no-show dan reschedule dapat berbeda per ruang. Status induk diturunkan sesuai asumsi MVP di [Architecture](Architecture.md).
- `booking_history` menyimpan aktor dan perubahan; `notifications` menyimpan penerima, jenis, waktu pembuatan dan status baca; pekerjaan worker mendukung reminder/no-show. Admin menerima event booking, cancel dan reschedule, tetapi tidak membaca notifikasi pribadi user lain.
- Penghapusan bersifat soft delete; retensi, snapshot, verifikasi restore dan bukti sebelum hapus permanen mengikuti asumsi MVP di [Architecture](Architecture.md). Backup lokal di workspace di-ignore Git; umur backup belum disetujui.
- Klaim idempotency booking scoped user dan endpoint, masa berlaku serta hasil sukses disimpan untuk retry sesuai asumsi MVP di [Architecture](Architecture.md); commit hasil dan booking atomik.

## Integritas dan transaksi

Usulan: simpan instant sebagai PostgreSQL `timestamptz`; zona IANA seri disimpan saat pembuatan dan tidak berubah ketika zona sistem berubah. Fallback UTC dan penolakan waktu DST ambigu/tidak ada mengikuti [Architecture](Architecture.md).

Interval booking dan nonaktif $[start,end)$. Exclusion constraint GiST pada ruang dan rentang alokasi yang memblokir ruang adalah usulan untuk mencegah bentrok paralel; hasil pencarian/rekomendasi bukan reservasi. Pembuatan seluruh ruang dan occurrence atomik; satu konflik menggagalkan permintaan. Recurring maksimal 90 occurrence dan 90 hari dari tanggal pertama seri berdasarkan selisih tanggal kalender lokal; tepat 90 hari diterima. Edit occurrence tetap dalam batas seri awal.

Cancel sebagian/semua ruang dan reschedule per ruang dimodelkan pada alokasi; pemilik/admin dapat reschedule ruang terdampak atau ruang lain tanpa bentrok. Cancel ulang dan penolakan perubahan alokasi berakhir mengikuti asumsi MVP di [Architecture](Architecture.md). Rekomendasi ruang sama/lain dan pilihan manual harus diperiksa ulang. Label dan agregasi campuran mengikuti asumsi MVP di [Architecture](Architecture.md).

Jika akhir nonaktif diketahui, alokasi terdampak tetap aktif dengan notifikasi dan opsi reschedule; jika tidak diketahui, hanya alokasi terdampak dibatalkan. Alokasi yang sudah batal tetap batal jika akhir kemudian diketahui. Penonaktifan ruang yang sedang digunakan berlaku setelah booking berjalan selesai; awal efektif dan validasi akhir mengikuti asumsi MVP di [Architecture](Architecture.md), dengan penerapan atomik terhadap booking bersamaan.

Check-in tepat pada deadline no-show ditolak; retry check-in yang berhasil mengembalikan status yang sama. Sinkronisasi per alokasi untuk mencegah race masih merupakan usulan. Detail lihat [Architecture](Architecture.md).
