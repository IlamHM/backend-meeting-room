import React, { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import "./style.css";
import Features, { Notifications } from "./features.jsx";

const base = (import.meta.env.VITE_API_BASE_URL || "/api/v1").replace(
  /\/$/,
  "",
);
function App() {
  const [token, setToken] = useState("");
  const [user, setUser] = useState(null);
  const [detailId, setDetailId] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [registering, setRegistering] = useState(false);
  const [name, setName] = useState("");
  const [authMessage, setAuthMessage] = useState("");
  const authError = useRef(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [rooms, setRooms] = useState(null);
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [searched, setSearched] = useState(false);
  const [selected, setSelected] = useState([]);
  const [bookings, setBookings] = useState(null);
  const [bookingError, setBookingError] = useState("");
  const [bookingBusy, setBookingBusy] = useState(false);
  const [frequency, setFrequency] = useState("");
  const [count, setCount] = useState(2);
  const [message, setMessage] = useState("");
  const [bookingCursor, setBookingCursor] = useState(null);
  const [roomCursor, setRoomCursor] = useState(null);
  const searchGeneration = useRef(0);
  const pendingBookings = useRef(new Map());
  const bookingGeneration = useRef(0);

  useEffect(() => {
    if (!token) return;
    loadBookings();
    return () => {
      bookingGeneration.current++;
    };
  }, [token]);

  async function request(path, options = {}) {
    const response = await fetch(base + path, {
      ...options,
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...options.headers,
      },
    });
    let body;
    try {
      body = await response.json();
    } catch {
      throw new Error(`Respons server tidak valid (${response.status}).`);
    }
    if (!response.ok)
      throw new Error(
        body?.error?.message || `Permintaan gagal (${response.status}).`,
      );
    return body;
  }
  async function login(event) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      if (registering) {
        const trimmed = name.trim();
        const bytes = new TextEncoder().encode(password).length;
        if (
          !trimmed ||
          [...trimmed].length > 100 ||
          /[\u0000-\u001f\u007f-\u009f]/.test(trimmed)
        )
          throw new Error("Nama harus 1–100 karakter tanpa karakter kontrol.");
        if (!/^[A-Za-z0-9._-]{3,32}$/.test(username))
          throw new Error(
            "Username harus 3–32 karakter ASCII huruf, angka, titik, garis bawah, atau hyphen.",
          );
        if (bytes < 8)
          throw new Error(
            "Kata sandi terlalu pendek. Tambahkan beberapa karakter.",
          );
        if (bytes > 72)
          throw new Error(
            "Kata sandi terlalu panjang. Kurangi beberapa karakter.",
          );
        await request("/auth/register", {
          method: "POST",
          body: JSON.stringify({ name: trimmed, username, password }),
        });
        setPassword("");
        setRegistering(false);
        setAuthMessage("Registrasi berhasil. Silakan masuk.");
        return;
      }
      const result = await request("/auth/login", {
        method: "POST",
        body: JSON.stringify({ username, password }),
      });
      const me = await request("/auth/me", {
        headers: { Authorization: `Bearer ${result.data.access_token}` },
      });
      setUser(me.data);
      setToken(result.data.access_token);
      setPassword("");
    } catch (e) {
      setError(e.message);
      setTimeout(() => authError.current?.focus(), 0);
    } finally {
      setBusy(false);
    }
  }
  async function search(event) {
    event.preventDefault();
    const generation = ++searchGeneration.current;
    setError("");
    setRooms(null);
    setRoomCursor(null);
    setSelected([]);
    setSearched(true);
    if (!start || !end || new Date(start) >= new Date(end)) {
      setError("Waktu selesai harus setelah waktu mulai.");
      return;
    }
    await loadRooms("", generation);
  }
  async function loadRooms(cursor, generation = searchGeneration.current) {
    setBusy(true);
    try {
      const query = new URLSearchParams({
        start: new Date(start).toISOString(),
        end: new Date(end).toISOString(),
        ...(cursor ? { cursor } : {}),
      });
      const result = await request(`/rooms?${query}`);
      if (generation === searchGeneration.current) {
        setRooms((previous) =>
          cursor ? [...(previous || []), ...result.data] : result.data,
        );
        setRoomCursor(result.meta?.next_cursor || null);
      }
    } catch (e) {
      if (generation === searchGeneration.current) setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  async function loadBookings(cursor = "") {
    const generation = ++bookingGeneration.current;
    setBookingBusy(true);
    setBookingError("");
    try {
      const result = await request(
        `/bookings${cursor ? `?${new URLSearchParams({ cursor })}` : ""}`,
      );
      if (generation !== bookingGeneration.current) return;
      setBookings((previous) =>
        cursor ? [...(previous || []), ...result.data] : result.data,
      );
      setBookingCursor(result.meta?.next_cursor || null);
    } catch (e) {
      if (generation === bookingGeneration.current) setBookingError(e.message);
    } finally {
      if (generation === bookingGeneration.current) setBookingBusy(false);
    }
  }
  async function createBooking(event) {
    event.preventDefault();
    setBookingError("");
    setMessage("");
    if (!selected.length || !rooms || !start || !end) {
      setBookingError("Cari dan pilih setidaknya satu ruang.");
      return;
    }
    if (
      frequency &&
      (!Number.isInteger(Number(count)) || count < 2 || count > 90)
    ) {
      setBookingError("Jumlah perulangan harus antara 2 dan 90.");
      return;
    }
    const payload = {
      allocations: selected.map((room_id) => ({
        room_id,
        start: new Date(start).toISOString(),
        end: new Date(end).toISOString(),
      })),
      ...(frequency ? { recurrence: { frequency, count: Number(count) } } : {}),
    };
    const body = JSON.stringify(payload);
    if (!pendingBookings.current.has(body))
      pendingBookings.current.set(body, crypto.randomUUID());
    const key = pendingBookings.current.get(body);
    setBookingBusy(true);
    try {
      await request("/bookings", {
        method: "POST",
        headers: { "Idempotency-Key": key },
        body,
      });
      pendingBookings.current.delete(body);
      setSelected([]);
      setRooms(null);
      setSearched(false);
      setMessage("Booking dibuat. Cari ulang untuk memperbarui ketersediaan.");
      await loadBookings();
    } catch (e) {
      setBookingError(
        `${e.message} Retry dengan pilihan yang sama menggunakan key yang sama selama halaman ini terbuka. Periksa daftar booking sebelum mencoba lagi, terutama setelah halaman dimuat ulang atau 24 jam.`,
      );
    } finally {
      setBookingBusy(false);
    }
  }
  async function bookingAction(id, action, payload) {
    setBookingBusy(true);
    setBookingError("");
    setMessage("");
    try {
      await request(`/bookings/${encodeURIComponent(id)}/${action}`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      setMessage("Perubahan booking berhasil.");
      await loadBookings();
    } catch (e) {
      setBookingError(e.message);
    } finally {
      setBookingBusy(false);
    }
  }
  return (
    <>
      <header>
        <div className="wrap top">
          <a className="brand" href="#main">
            <span className="mark" aria-hidden="true">
              r.
            </span>{" "}
            ruang bersama
          </a>
          {token && (
            <nav className="navigation" aria-label="Navigasi utama">
              <a href="#rooms-title">Ruang</a>
              <a href="#agenda-title">Booking</a>
              {user?.role === "admin" && (
                <a href="#admin-rooms">Kelola ruang</a>
              )}
              <Notifications request={request} user={user} />
              <button
                className="outline"
                onClick={() => {
                  searchGeneration.current++;
                  pendingBookings.current.clear();
                  setRoomCursor(null);
                  setToken("");
                  setUser(null);
                  setRooms(null);
                  setBookings(null);
                  setDetailId("");
                  setSelected([]);
                  setSearched(false);
                  setMessage("");
                  setBookingError("");
                }}
              >
                <svg
                  className="nav-icon"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  aria-hidden="true"
                >
                  <path d="M10 17l5-5-5-5M15 12H3M14 3h5a2 2 0 012 2v14a2 2 0 01-2 2h-5" />
                </svg>
                Keluar
              </button>
            </nav>
          )}
        </div>
      </header>
      <main className={`wrap ${!token ? "auth-layout" : ""}`} id="main">
        {token && (
          <div className="intro">
            <p className="eyebrow">Ruang untuk ide yang lebih besar / 01</p>
            <h1>
              Temukan ruang
              <br />
              untuk bertemu.
            </h1>
            <p>
              Dari diskusi singkat sampai ide besar, ada ruang untuk setiap
              cerita.
            </p>
          </div>
        )}
        {error && (
          <p className="error" role="alert" tabIndex="-1" ref={authError}>
            {error}
          </p>
        )}
        {!token ? (
          <section className="panel narrow">
            <h2>{registering ? "Daftar." : "Masuk."}</h2>
            {authMessage && <p role="status">{authMessage}</p>}
            <form onSubmit={login}>
              {registering && (
                <>
                  <label htmlFor="name">Nama</label>
                  <input
                    id="name"
                    required
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                  />
                  <p>1–100 karakter tanpa karakter kontrol.</p>
                </>
              )}
              <label htmlFor="username">Nama pengguna</label>
              <input
                id="username"
                autoComplete="username"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                aria-describedby={registering ? "username-help" : undefined}
              />
              {registering && (
                <p id="username-help">
                  3–32 karakter; huruf besar dan kecil dibedakan.
                </p>
              )}
              <label htmlFor="password">Kata sandi</label>
              <input
                id="password"
                type="password"
                autoComplete={registering ? "new-password" : "current-password"}
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
              <button className="button" disabled={busy}>
                {busy ? "Memproses…" : registering ? "Daftar" : "Masuk →"}
              </button>
            </form>
            {registering && (
              <p>
                Untuk huruf biasa dan angka, gunakan 8–72 karakter. Beberapa
                karakter, seperti emoji, dapat dihitung lebih dari satu.
              </p>
            )}
            <button
              type="button"
              className="outline spaced"
              onClick={() => {
                setRegistering(!registering);
                setError("");
                setAuthMessage("");
                setPassword("");
              }}
            >
              {registering ? "Kembali masuk" : "Buat akun"}
            </button>
          </section>
        ) : (
          <>
            <section className="search">
              <h2>
                <span aria-hidden="true">▦ </span>Cari ruang yang pas.
              </h2>
              <p>Pilih waktu pertemuan untuk melihat ketersediaan.</p>
              <form onSubmit={search}>
                <div className="fields">
                  <div>
                    <label htmlFor="start">Mulai</label>
                    <input
                      id="start"
                      type="datetime-local"
                      required
                      value={start}
                      onChange={(e) => {
                        searchGeneration.current++;
                        setRoomCursor(null);
                        setStart(e.target.value);
                        setRooms(null);
                        setSelected([]);
                        setSearched(false);
                      }}
                    />
                  </div>
                  <div>
                    <label htmlFor="end">Selesai</label>
                    <input
                      id="end"
                      type="datetime-local"
                      required
                      value={end}
                      onChange={(e) => {
                        searchGeneration.current++;
                        setRoomCursor(null);
                        setEnd(e.target.value);
                        setRooms(null);
                        setSelected([]);
                        setSearched(false);
                      }}
                    />
                  </div>
                  <button className="button" disabled={busy}>
                    {busy ? "Mencari…" : "Cari ruang →"}
                  </button>
                </div>
              </form>
            </section>
            <section aria-labelledby="rooms-title">
              <div className="section-title">
                <p className="eyebrow">PILIH RUANGMU</p>
                <h2 id="rooms-title">Ruang untuk setiap ide.</h2>
              </div>
              <div role="status">
                {busy
                  ? "Memuat ruang…"
                  : !searched
                    ? "Pilih waktu untuk mencari ruang."
                    : rooms && rooms.length === 0
                      ? "Tidak ada ruang tersedia."
                      : null}
              </div>
              <div className="rooms">
                {rooms?.map((room, i) => (
                  <article className="room" key={room.id}>
                    <div className="art">
                      <span>{String(i + 1).padStart(2, "0")} /</span>
                    </div>
                    <div className="room-body">
                      <h3>{room.name}</h3>
                      <p>
                        <span aria-hidden="true">✓ </span>Tersedia
                      </p>
                      <p>Hingga {room.capacity} orang</p>
                      <label>
                        <input
                          type="checkbox"
                          checked={selected.includes(room.id)}
                          onChange={(e) =>
                            setSelected(
                              e.target.checked
                                ? [...selected, room.id]
                                : selected.filter((id) => id !== room.id),
                            )
                          }
                        />{" "}
                        Pilih ruang
                      </label>
                    </div>
                  </article>
                ))}
              </div>
              {roomCursor && (
                <button
                  type="button"
                  className="outline"
                  disabled={busy}
                  onClick={() => loadRooms(roomCursor)}
                >
                  Muat ruang berikutnya
                </button>
              )}
              {rooms?.length > 0 && (
                <form className="panel booking-form" onSubmit={createBooking}>
                  <h2>Buat booking.</h2>
                  <p>
                    Dipilih: {selected.length} ruang. Ketersediaan diperiksa
                    kembali saat menyimpan.
                  </p>
                  <label htmlFor="frequency">Perulangan</label>
                  <select
                    id="frequency"
                    value={frequency}
                    onChange={(e) => setFrequency(e.target.value)}
                  >
                    <option value="">Sekali</option>
                    <option value="daily">Harian</option>
                    <option value="weekly">Mingguan</option>
                  </select>
                  {frequency && (
                    <>
                      <label htmlFor="count">
                        Jumlah occurrence, termasuk pertama (2–90)
                      </label>
                      <input
                        id="count"
                        type="number"
                        min="2"
                        max="90"
                        required
                        value={count}
                        onChange={(e) => setCount(e.target.value)}
                      />
                    </>
                  )}
                  <button
                    className="button"
                    disabled={bookingBusy || !selected.length}
                  >
                    {bookingBusy ? "Memproses…" : "Buat booking"}
                  </button>
                </form>
              )}
            </section>
            <section className="panel agenda" aria-labelledby="agenda-title">
              <h2 id="agenda-title">
                <span aria-hidden="true">▣ </span>Booking kamu.
              </h2>
              <button
                className="outline"
                disabled={bookingBusy}
                onClick={() => loadBookings()}
              >
                Perbarui
              </button>
              {message && <p role="status">{message}</p>}
              {bookingError && (
                <p className="error" role="alert">
                  {bookingError}
                </p>
              )}
              {bookingBusy && <p role="status">Memproses…</p>}
              {bookings && bookings.length === 0 && <p>Belum ada booking.</p>}
              {bookings?.length > 0 && (
                <>
                  <p id="booking-scroll-help">
                    Geser tabel secara horizontal untuk melihat semua kolom.
                  </p>
                  <div
                    className="table-scroll"
                    tabIndex="0"
                    role="region"
                    aria-label="Tabel booking"
                    aria-describedby="booking-scroll-help"
                  >
                    <table className="booking-table">
                      <caption>Daftar booking dan alokasi ruang</caption>
                      <thead>
                        <tr>
                          <th scope="col">Pertemuan / ruang</th>
                          <th scope="col">Tanggal dan waktu</th>
                          <th scope="col">Status</th>
                          <th scope="col">Tindakan</th>
                        </tr>
                      </thead>
                      <tbody>
                        {bookings.flatMap((booking) =>
                          (booking.allocations?.length
                            ? booking.allocations
                            : [null]
                          ).map((allocation, index) => (
                            <tr key={allocation?.id || booking.id}>
                              <td>
                                <strong>
                                  {allocation?.room_name || "Pertemuan"}
                                </strong>
                              </td>
                              <td>
                                {allocation ? (
                                  <>
                                    {new Date(allocation.start).toLocaleString(
                                      "id-ID",
                                    )}{" "}
                                    –{" "}
                                    {new Date(allocation.end).toLocaleString(
                                      "id-ID",
                                    )}
                                  </>
                                ) : (
                                  "—"
                                )}
                              </td>
                              <td>
                                Booking: {booking.status}
                                {allocation && (
                                  <>
                                    <br />
                                    Ruang: {allocation.status}
                                  </>
                                )}
                              </td>
                              <td className="table-actions">
                                {index === 0 && (
                                  <a
                                    className="outline action-link"
                                    href="#booking-detail"
                                    onClick={() => setDetailId(booking.id)}
                                  >
                                    Lihat detail
                                  </a>
                                )}
                                {(user?.role === "admin" ||
                                  booking.owner_id === user?.id) &&
                                  allocation?.status === "booked" && (
                                    <>
                                      <button
                                        className="outline"
                                        disabled={bookingBusy}
                                        onClick={() =>
                                          bookingAction(
                                            booking.id,
                                            "check-in",
                                            {
                                              allocation_id: allocation.id,
                                            },
                                          )
                                        }
                                      >
                                        Check-in ruang
                                      </button>{" "}
                                      <button
                                        className="outline"
                                        disabled={bookingBusy}
                                        onClick={() => {
                                          if (
                                            window.confirm(
                                              "Batalkan alokasi ruang ini?",
                                            )
                                          )
                                            bookingAction(
                                              booking.id,
                                              "cancel",
                                              {
                                                allocation_ids: [allocation.id],
                                              },
                                            );
                                        }}
                                      >
                                        Batalkan ruang
                                      </button>
                                    </>
                                  )}
                              </td>
                            </tr>
                          )),
                        )}
                      </tbody>
                    </table>
                  </div>
                </>
              )}
              {bookingCursor && (
                <button
                  className="outline"
                  disabled={bookingBusy}
                  onClick={() => loadBookings(bookingCursor)}
                >
                  Muat lebih banyak
                </button>
              )}
            </section>
            <Features request={request} detailId={detailId} user={user} />
          </>
        )}
      </main>
      <footer>
        <div className="wrap">ruang bersama · meeting room</div>
      </footer>
    </>
  );
}
createRoot(document.getElementById("root")).render(<App />);
