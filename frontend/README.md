# Frontend

Salin `.env.example` ke `.env.local` bila perlu mengubah `VITE_API_BASE_URL`. Nilainya adalah prefix API lengkap, misalnya `http://localhost:8080/api/v1`; default `/api/v1` menggunakan origin frontend. Untuk origin berbeda, API perlu mengizinkan CORS. Jangan menaruh kredensial di variabel `VITE_` karena nilainya disertakan dalam bundle browser.

Jalankan `npm run dev` untuk pengembangan dan `npm run build` untuk build. Token hanya disimpan dalam memori selama sesi halaman. Fitur admin ditampilkan untuk pengguna yang masuk, tetapi otorisasinya tetap diperiksa API.
