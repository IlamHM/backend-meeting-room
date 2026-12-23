# PRD

> Rancangan statis; belum diimplementasikan atau diverifikasi. Sumber: [brief](../Technical%20Test%20-%20Backend%20Developer_Dikshatek.md) dan keputusan terbaru user.

## Kebutuhan dan keputusan

- Backend Go/Gin, PostgreSQL dan REST; React/Vite untuk frontend. Prototype HTML merupakan gambaran awal dan perlu disesuaikan dengan backend final, bukan kontrak final.
- Kelola dan cari ruang, booking multi-ruang, recurring, riwayat, notifikasi event dan reminder, serta pelepasan otomatis ruang yang tidak digunakan. Tidak boleh ada double-booking.
- Booking masa lalu dilarang. Booking yang sedang berlangsung hanya boleh dibuat sebelum 15 menit sejak mulai; tepat 15 menit ditolak. Asumsi penolakan alokasi yang sudah berakhir tercatat di Architecture.
- Recurring harian/mingguan dibuat atomik, maksimal 90 occurrence dan occurrence terakhir maksimal 90 hari sejak tanggal occurrence pertama, berdasarkan selisih tanggal kalender lokal; tepat 90 hari diterima. Edit/cancel seri untuk MVP per occurrence; edit occurrence tetap dalam batas 90 hari seri awal.
- Aplikasi membaca zona sistem tempat berjalan; jika tidak tersedia, fallback UTC. Asumsi MVP tentang perubahan zona dan DST tercatat di [Architecture](Architecture.md) dan disetujui sebagai kontrak MVP.
- Check-in per ruang dibuka 15 menit sebelum mulai; deadline no-show adalah 15 menit setelah mulai atau saat berakhir jika durasi lebih pendek. Check-in tepat pada deadline ditolak; retry check-in yang berhasil mengembalikan status yang sama. Reminder 15 menit sebelum mulai. Penyelesaian race masih perlu diperjelas.
- Pemilik dapat membatalkan sebagian atau semua ruang dan mengubah jadwal per ruang; admin juga dapat mengelola booking. Reschedule ruang terdampak maupun ruang lain oleh pemilik/admin tidak boleh bentrok. Rekomendasi mencakup ruang yang sama maupun ruang lain, dengan pilihan manual dan pemeriksaan ulang ketersediaan.
- Ruang nonaktif tetap terlihat dan tidak dapat dibooking selama nonaktif. Jika akhir diketahui, booking terdampak tetap aktif dan user dinotifikasi serta dapat reschedule; notifikasi juga untuk booking mulai sampai 15 menit setelah akhir nonaktif. Jika akhir tidak diketahui, hanya alokasi terdampak dibatalkan dan user dinotifikasi. Alokasi yang telah batal tetap batal sekalipun akhir nonaktif kemudian diketahui. Nonaktif ruang yang sedang dipakai berlaku setelah booking berjalan selesai. Interval mulai inklusif dan selesai eksklusif.
- Jika semua alokasi batal, no-show expired, atau nonaktif, status induk mencerminkan keadaan tersebut; label dan agregasi mengikuti asumsi MVP di Architecture. Penghapusan menggunakan soft delete.
- Retensi riwayat 90 hari sejak booking selesai dan notifikasi 90 hari sejak dibuat. Backup harus berhasil sebelum hapus; backup lokal berada di workspace dan di-ignore Git. Mekanisme verifikasi dan penghapusan adalah asumsi MVP di Architecture; umur backup belum disetujui.
- Notifikasi in-app melalui API; admin tidak melihat notifikasi pribadi user lain, tetapi menerima notifikasi booking, cancel dan reschedule. In-app tidak menjamin dibaca; kecukupannya perlu dikonfirmasi kepada evaluator.
- Dua ide tambahan target: idempotency booking dan observabilitas worker. Aturan idempotency adalah asumsi MVP di Architecture; detail observabilitas belum final. README wajib menjelaskan cara lokal dan Docker; CI/CD adalah bonus. Kompatibilitas Docker/Podman belum diverifikasi.

## Deliverables

Migrasi skema, seed, API terlindung, validasi dan respons/error konsisten; container dimulai satu perintah. Source dan riwayat commit, `.env.example`, README (lokal/Docker, endpoint, tes, ide dan alasan, library, penggunaan AI) serta design note diperlukan. Frontend production bersifat bonus brief.

## Keputusan yang masih terbuka

- Penyelesaian race check-in/no-show; asumsi booking berakhir dan larangan perubahan tercatat di Architecture.
- Rincian di luar asumsi agregasi status induk dan soft delete MVP tercatat di Architecture.
- Rincian di luar kriteria rekomendasi, perilaku reschedule dan waktu efektif penonaktifan MVP tercatat di Architecture.
- Umur dan pemusnahan backup belum disetujui; rincian akses/jenis notifikasi admin masih terbuka. Mekanisme backup dan hubungan soft delete dengan retensi adalah asumsi MVP di Architecture.
- Scope frontend, latensi worker, lifecycle token di luar kontrak MVP, TLS dan kecukupan in-app; provider Podman, kompatibilitas Docker, serta detail observabilitas.

Tidak ada tes aplikasi, migrasi, container, keamanan runtime atau kompatibilitas Docker yang telah dijalankan. Kontrak dan asumsi MVP disetujui user pada 20:19; FE dan BE dapat bekerja paralel berdasarkan kontrak tersebut. Butir yang masih terbuka tidak dianggap telah diputuskan.
