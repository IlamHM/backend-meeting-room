import React, { useState, useEffect, useRef } from "react";

const id = encodeURIComponent;
const local = (value) => {
  const d = new Date(value);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
};
const stamp = (value) =>
  value ? new Date(value).toLocaleString("id-ID") : "—";
const wire = (value) => new Date(value).toISOString();

function List({ title, path, request, render }) {
  const [items, setItems] = useState(null),
    [cursor, setCursor] = useState(null),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const generation = useRef(0);
  async function load(next = "") {
    const current = ++generation.current;
    setBusy(true);
    setError("");
    try {
      const r = await request(
        path + (next ? `?${new URLSearchParams({ cursor: next })}` : ""),
      );
      if (current !== generation.current) return;
      setItems((old) => (next ? [...(old || []), ...r.data] : r.data));
      setCursor(r.meta?.next_cursor || null);
    } catch (e) {
      if (current === generation.current) setError(e.message);
    } finally {
      if (current === generation.current) setBusy(false);
    }
  }
  useEffect(() => {
    load();
    return () => {
      generation.current++;
    };
  }, [path]);
  return (
    <section className="panel agenda">
      <h2>{title}</h2>
      <button className="outline" disabled={busy} onClick={() => load()}>
        {" "}
        Perbarui
      </button>
      {busy && <p role="status">Memuat…</p>}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {items?.length === 0 && <p>Belum ada data.</p>}
      {items?.map((item) => (
        <article className="booking" key={item.id}>
          {render(item, (updated) =>
            setItems((old) =>
              old.map((x) => (x.id === updated.id ? updated : x)),
            ),
          )}
        </article>
      ))}
      {cursor && (
        <button
          className="outline"
          disabled={busy}
          onClick={() => load(cursor)}
        >
          Muat lebih banyak
        </button>
      )}
    </section>
  );
}

function Participants({ request, booking, user }) {
  const [items, setItems] = useState(null),
    [cursor, setCursor] = useState(null),
    [username, setUsername] = useState(""),
    [found, setFound] = useState(null),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const manager = user?.role === "admin" || user?.id === booking.owner_id;
  const path = `/bookings/${id(booking.id)}/participants`;
  async function load(next = "") {
    setBusy(true);
    setError("");
    try {
      const r = await request(
        path + (next ? `?${new URLSearchParams({ cursor: next })}` : ""),
      );
      setItems((old) => (next ? [...(old || []), ...r.data] : r.data));
      setCursor(r.meta?.next_cursor || null);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    load();
  }, [booking.id]);
  async function mutate(url, method, body) {
    setBusy(true);
    setError("");
    try {
      await request(url, {
        method,
        ...(body ? { body: JSON.stringify(body) } : {}),
      });
      await load();
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  async function lookup(e) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setFound(null);
    try {
      const r = await request(`/users?${new URLSearchParams({ username })}`);
      setFound(r.data);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section>
      <h3>
        <span aria-hidden="true">♙ </span>Peserta occurrence
      </h3>
      <p>
        Check-in individu terpisah dari check-in ruang. Server menentukan
        jendela check-in.
      </p>
      {manager && (
        <form onSubmit={lookup}>
          <label htmlFor="participant-username">Username tepat</label>
          <input
            id="participant-username"
            required
            value={username}
            onChange={(e) => {
              setUsername(e.target.value);
              setFound(null);
            }}
          />
          <button className="outline spaced" disabled={busy}>
            Cari akun
          </button>
        </form>
      )}
      {found?.length === 0 && <p>Akun tidak ditemukan.</p>}
      {found?.map((p) => (
        <p key={p.id}>
          {p.name} · {p.username}{" "}
          <button
            className="outline"
            disabled={busy}
            onClick={() => mutate(path, "POST", { user_id: p.id })}
          >
            Undang
          </button>
        </p>
      ))}
      {busy && <p role="status">Memproses…</p>}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {items?.length === 0 && <p>Belum ada peserta.</p>}
      {items && items.length > 0 && (
        <>
          <p id="participants-scroll-help">
            Geser tabel secara horizontal untuk melihat semua kolom.
          </p>
          <div
            className="table-scroll"
            tabIndex="0"
            role="region"
            aria-label="Tabel peserta, geser untuk melihat semua kolom"
            aria-describedby="participants-scroll-help"
          >
            <table>
              <caption>Peserta occurrence</caption>
              <thead>
                <tr>
                  <th scope="col">Nama / username</th>
                  <th scope="col">Respons</th>
                  <th scope="col">Check-in individu</th>
                  <th scope="col">Tindakan</th>
                </tr>
              </thead>
              <tbody>
                {items.map((p) => (
                  <tr key={p.user_id}>
                    <td>
                      {p.name} · {p.username}
                    </td>
                    <td>
                      {{
                        pending: "Belum merespons",
                        accepted: "Hadir",
                        declined: "Menolak",
                      }[p.response] || p.response}
                    </td>
                    <td>
                      {p.checked_in_at
                        ? stamp(p.checked_in_at)
                        : "Belum check-in"}
                    </td>
                    <td>
                      {p.user_id === user?.id && (
                        <>
                          <button
                            className="outline"
                            disabled={busy}
                            onClick={() =>
                              mutate(`${path}/me/response`, "PUT", {
                                response: "accepted",
                              })
                            }
                          >
                            Hadir
                          </button>{" "}
                          <button
                            className="outline"
                            disabled={busy}
                            onClick={() =>
                              mutate(`${path}/me/response`, "PUT", {
                                response: "declined",
                              })
                            }
                          >
                            Menolak
                          </button>{" "}
                        </>
                      )}
                      {(manager || p.user_id === user?.id) && (
                        <button
                          className="outline"
                          disabled={busy}
                          onClick={() =>
                            mutate(
                              `${path}/${id(p.user_id)}/check-in`,
                              "POST",
                              {},
                            )
                          }
                        >
                          Check-in individu
                        </button>
                      )}{" "}
                      {manager && (
                        <button
                          className="outline"
                          disabled={busy}
                          onClick={() =>
                            mutate(`${path}/${id(p.user_id)}`, "DELETE")
                          }
                        >
                          Hapus peserta
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      {cursor && (
        <button
          className="outline"
          disabled={busy}
          onClick={() => load(cursor)}
        >
          Muat peserta berikutnya
        </button>
      )}
      {error && (
        <button className="outline" disabled={busy} onClick={() => load()}>
          Coba lagi
        </button>
      )}
    </section>
  );
}

function Detail({ request, detailId, user }) {
  const [bookingId, setBookingId] = useState(""),
    [booking, setBooking] = useState(null),
    [allocation, setAllocation] = useState(""),
    [start, setStart] = useState(""),
    [end, setEnd] = useState(""),
    [room, setRoom] = useState("");
  const [candidates, setCandidates] = useState(null),
    [cursor, setCursor] = useState(null),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [message, setMessage] = useState("");
  useEffect(() => {
    if (detailId) {
      let active = true;
      setBookingId(detailId);
      setBusy(true);
      setError("");
      setMessage("");
      setBooking(null);
      setCandidates(null);
      request("/bookings/" + id(detailId))
        .then((r) => {
          if (active) {
            setBooking(r.data);
            setAllocation("");
          }
        })
        .catch((e) => {
          if (active) setError(e.message);
        })
        .finally(() => {
          if (active) setBusy(false);
        });
      return () => {
        active = false;
      };
    }
  }, [detailId]);
  async function open(e) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    setBooking(null);
    setCandidates(null);
    try {
      const r = await request(`/bookings/${id(bookingId)}`);
      setBooking(r.data);
      setAllocation("");
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  function choose(value) {
    setAllocation(value);
    setCandidates(null);
    const a = booking.allocations.find((x) => x.id === value);
    setStart(a ? local(a.start) : "");
    setEnd(a ? local(a.end) : "");
    setRoom(a?.room_id || "");
  }
  async function recommend(next = "") {
    setBusy(true);
    setError("");
    try {
      if (!allocation || !start || !end || new Date(start) >= new Date(end))
        throw new Error("Pilih alokasi dan interval yang valid.");
      const q = new URLSearchParams({
        booking_id: booking.id,
        allocation_id: allocation,
        start: wire(start),
        end: wire(end),
        ...(next ? { cursor: next } : {}),
      });
      const r = await request(`/rooms/recommendations?${q}`);
      setCandidates((old) => (next ? [...(old || []), ...r.data] : r.data));
      setCursor(r.meta?.next_cursor || null);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  async function save(e) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    try {
      if (new Date(start) >= new Date(end))
        throw new Error("Waktu selesai harus setelah waktu mulai.");
      const r = await request(`/bookings/${id(booking.id)}`, {
        method: "PATCH",
        body: JSON.stringify({
          allocations: [
            {
              id: allocation,
              room_id: room,
              start: wire(start),
              end: wire(end),
            },
          ],
        }),
      });
      setBooking(r.data);
      setMessage("Reschedule berhasil.");
      setCandidates(null);
    } catch (e) {
      setError(
        `${e.message} Input tetap tersedia; periksa kembali ketersediaan.`,
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel agenda" id="booking-detail">
      <h2>Detail booking</h2>
      {!detailId && <p>Pilih booking untuk melihat detail.</p>}
      <details>
        <summary>Buka dengan ID booking</summary>
        <form onSubmit={open}>
          <label htmlFor="booking-id">ID booking</label>
          <input
            id="booking-id"
            required
            value={bookingId}
            onChange={(e) => setBookingId(e.target.value)}
          />
          <button className="outline spaced" disabled={busy}>
            Buka detail
          </button>
        </form>
      </details>
      {busy && <p role="status">Memproses…</p>}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {message && <p role="status">{message}</p>}
      {booking && (
        <>
          <p>Status: {booking.status}</p>
          {booking.allocations?.map((a) => (
            <p key={a.id}>
              {a.room_name || "Ruang"} · {stamp(a.start)} – {stamp(a.end)} ·{" "}
              {a.status}
            </p>
          ))}
          <Participants
            key={booking.id}
            request={request}
            booking={booking}
            user={user}
          />
          {(user?.role === "admin" || user?.id === booking.owner_id) && (
            <>
              <h3>Reschedule alokasi</h3>
              <form onSubmit={save}>
                <label htmlFor="allocation">Alokasi booked</label>
                <select
                  id="allocation"
                  required
                  value={allocation}
                  onChange={(e) => choose(e.target.value)}
                >
                  <option value="">Pilih alokasi</option>
                  {booking.allocations
                    ?.filter((a) => a.status === "booked")
                    .map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.room_name || "Ruang"} · {stamp(a.start)} –{" "}
                        {stamp(a.end)}
                      </option>
                    ))}
                </select>
                {allocation && (
                  <>
                    <label htmlFor="res-start">Mulai baru</label>
                    <input
                      id="res-start"
                      type="datetime-local"
                      required
                      value={start}
                      onChange={(e) => {
                        setStart(e.target.value);
                        setCandidates(null);
                      }}
                    />
                    <label htmlFor="res-end">Selesai baru</label>
                    <input
                      id="res-end"
                      type="datetime-local"
                      required
                      value={end}
                      onChange={(e) => {
                        setEnd(e.target.value);
                        setCandidates(null);
                      }}
                    />
                    <button
                      type="button"
                      className="outline spaced"
                      disabled={busy}
                      onClick={() => recommend()}
                    >
                      Cek rekomendasi
                    </button>
                    <p>
                      Rekomendasi bukan reservasi; konflik diperiksa saat
                      menyimpan.
                    </p>
                    {candidates?.length === 0 && (
                      <p>Tidak ada ruang yang direkomendasikan.</p>
                    )}
                    {candidates?.map((r) => (
                      <p key={r.id}>
                        {r.name} · kapasitas {r.capacity} ·{" "}
                        <button
                          type="button"
                          className="outline"
                          onClick={() => setRoom(r.id)}
                        >
                          Pilih
                        </button>
                      </p>
                    ))}
                    {cursor && candidates && (
                      <button
                        type="button"
                        className="outline"
                        disabled={busy}
                        onClick={() => recommend(cursor)}
                      >
                        Muat rekomendasi berikutnya
                      </button>
                    )}
                    <label htmlFor="res-room">
                      ID ruang pilihan (dapat diisi manual)
                    </label>
                    <input
                      id="res-room"
                      required
                      value={room}
                      onChange={(e) => setRoom(e.target.value)}
                    />
                    <button className="button spaced" disabled={busy}>
                      Simpan reschedule
                    </button>
                  </>
                )}
              </form>
              <List
                key={booking.id}
                title="Riwayat occurrence."
                path={`/bookings/${id(booking.id)}/history`}
                request={request}
                render={(h) => (
                  <>
                    <p>
                      <strong>{h.action}</strong> · {stamp(h.occurred_at)}
                    </p>
                  </>
                )}
              />
            </>
          )}
        </>
      )}
    </section>
  );
}

function Notification({ item, request, update, refresh }) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  async function mark() {
    setBusy(true);
    setError("");
    try {
      const r = await request(`/notifications/${id(item.id)}`, {
        method: "PATCH",
        body: JSON.stringify({ read: true }),
      });
      update(r.data);
      await refresh();
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <p>
        <strong>{item.type}</strong> · {stamp(item.created_at)}
      </p>
      <p>{item.read_at ? `Dibaca ${stamp(item.read_at)}` : "Belum dibaca"}</p>
      {!item.read_at && (
        <button className="outline" disabled={busy} onClick={mark}>
          {busy ? "Memproses…" : "Tandai dibaca"}
        </button>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </>
  );
}

function Admin({ request }) {
  const [rooms, setRooms] = useState(null),
    [cursor, setCursor] = useState(null),
    [selected, setSelected] = useState(""),
    [name, setName] = useState(""),
    [capacity, setCapacity] = useState(""),
    [start, setStart] = useState(""),
    [end, setEnd] = useState(""),
    [clear, setClear] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [message, setMessage] = useState("");
  const generation = useRef(0);
  async function load(next = "") {
    const current = ++generation.current;
    setBusy(true);
    setError("");
    try {
      const r = await request(
        `/rooms${next ? `?${new URLSearchParams({ cursor: next })}` : ""}`,
      );
      if (current !== generation.current) return;
      setRooms((old) => (next ? [...(old || []), ...r.data] : r.data));
      setCursor(r.meta?.next_cursor || null);
    } catch (e) {
      if (current === generation.current) setError(e.message);
    } finally {
      if (current === generation.current) setBusy(false);
    }
  }
  useEffect(() => {
    load();
    return () => {
      generation.current++;
    };
  }, []);
  function edit(r) {
    setSelected(r.id);
    setName(r.name);
    setCapacity(r.capacity);
    setStart(r.inactive_period ? local(r.inactive_period.start) : "");
    setEnd(r.inactive_period?.end ? local(r.inactive_period.end) : "");
    setClear(false);
  }
  function reset() {
    setSelected("");
    setName("");
    setCapacity("");
    setStart("");
    setEnd("");
    setClear(false);
  }
  async function save(e) {
    e.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    try {
      if (
        selected &&
        !clear &&
        end &&
        (!start || new Date(end) <= new Date(start))
      )
        throw new Error("Akhir periode harus setelah awal.");
      const body = {
        name,
        capacity: Number(capacity),
        ...(selected &&
          (clear
            ? { inactive_period: null }
            : start
              ? {
                  inactive_period: {
                    start: wire(start),
                    end: end ? wire(end) : null,
                  },
                }
              : {})),
      };
      const r = await request(selected ? `/rooms/${id(selected)}` : "/rooms", {
        method: selected ? "PATCH" : "POST",
        body: JSON.stringify(body),
      });
      setMessage(
        `Tersimpan. Periode efektif dari API: ${r.data.inactive_period ? `${stamp(r.data.inactive_period.start)} – ${stamp(r.data.inactive_period.end)}` : "tidak ada"}.`,
      );
      edit(r.data);
      await load();
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel agenda" id="admin-rooms">
      <h2>Kelola ruang (admin).</h2>
      <p>
        Daftar tanpa interval mencakup ruang nonaktif. Akses perubahan
        ditentukan server.
      </p>
      <button className="outline" disabled={busy} onClick={() => load()}>
        Perbarui
      </button>
      {busy && <p role="status">Memproses…</p>}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {message && <p role="status">{message}</p>}
      {rooms?.length === 0 && <p>Belum ada ruang.</p>}
      {rooms?.map((r) => (
        <article className="booking" key={r.id}>
          <h3>{r.name}</h3>
          <p>Kapasitas {r.capacity}</p>
          <p>
            Periode nonaktif efektif:{" "}
            {r.inactive_period
              ? `${stamp(r.inactive_period.start)} – ${r.inactive_period.end ? stamp(r.inactive_period.end) : "tanpa akhir diketahui"}`
              : "tidak ada"}
          </p>
          <button className="outline" onClick={() => edit(r)}>
            Ubah {r.name}
          </button>
        </article>
      ))}
      {cursor && (
        <button
          className="outline"
          disabled={busy}
          onClick={() => load(cursor)}
        >
          Muat lebih banyak
        </button>
      )}
      <form onSubmit={save}>
        <h3>{selected ? `Ubah ruang ${name}` : "Buat ruang"}</h3>
        <label htmlFor="room-name">Nama</label>
        <input
          id="room-name"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <label htmlFor="capacity">Kapasitas</label>
        <input
          id="capacity"
          type="number"
          min="1"
          step="1"
          required
          value={capacity}
          onChange={(e) => setCapacity(e.target.value)}
        />
        {selected && (
          <>
            <label htmlFor="inactive-start">Awal nonaktif</label>
            <input
              id="inactive-start"
              type="datetime-local"
              disabled={clear}
              value={start}
              onChange={(e) => setStart(e.target.value)}
            />
            <label htmlFor="inactive-end">
              Akhir nonaktif (kosong jika belum diketahui)
            </label>
            <input
              id="inactive-end"
              type="datetime-local"
              disabled={clear}
              value={end}
              onChange={(e) => setEnd(e.target.value)}
            />
            <label>
              <input
                type="checkbox"
                checked={clear}
                onChange={(e) => setClear(e.target.checked)}
              />{" "}
              Hapus periode nonaktif
            </label>
          </>
        )}
        <button className="button spaced" disabled={busy}>
          Simpan
        </button>
        {selected && (
          <button type="button" className="outline spaced" onClick={reset}>
            Buat ruang baru
          </button>
        )}
      </form>
    </section>
  );
}

export function Notifications({ request, user }) {
  const [unread, setUnread] = useState(null);
  const [stale, setStale] = useState(false);
  const [open, setOpen] = useState(false);
  const button = useRef(null);
  const container = useRef(null);
  const refreshGeneration = useRef(0);
  async function refresh() {
    if (document.hidden) return;
    const current = ++refreshGeneration.current;
    try {
      const result = await request("/notifications");
      if (current !== refreshGeneration.current) return;
      if (Number.isInteger(result.meta?.unread_count)) {
        setUnread(result.meta.unread_count);
        setStale(false);
      } else setStale(true);
    } catch {
      if (current === refreshGeneration.current) setStale(true);
    }
  }
  useEffect(() => {
    refresh();
    const timer = setInterval(refresh, 15000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      refreshGeneration.current++;
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [user?.id]);
  useEffect(() => {
    if (!open) return;
    function closeOutside(event) {
      if (!container.current?.contains(event.target)) setOpen(false);
    }
    document.addEventListener("pointerdown", closeOutside);
    return () => document.removeEventListener("pointerdown", closeOutside);
  }, [open]);
  return (
    <div
      className="notification-menu"
      ref={container}
      onKeyDown={(event) => {
        if (event.key === "Escape" && open) {
          setOpen(false);
          button.current?.focus();
        }
      }}
    >
      <button
        ref={button}
        type="button"
        className="outline notification-toggle"
        aria-expanded={open}
        aria-controls="notifications"
        aria-label={`Notifikasi, belum dibaca: ${unread === null ? "belum tersedia" : unread}${stale ? ", mungkin tidak terbaru" : ""}`}
        onClick={() => setOpen(!open)}
      >
        <svg
          className="nav-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          aria-hidden="true"
        >
          <path d="M18 8a6 6 0 00-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4" />
        </svg>
        {unread !== null && (
          <span className="notification-badge" aria-hidden="true">
            {unread}
          </span>
        )}
      </button>
      <div id="notifications" className="notification-popover" hidden={!open}>
        <p>
          Notifikasi belum dibaca: {unread === null ? "belum tersedia" : unread}
          {stale ? " (mungkin tidak terbaru)" : ""}
        </p>
        {stale && (
          <button className="outline" onClick={refresh}>
            Coba perbarui notifikasi
          </button>
        )}
        {open && (
          <List
            title="Notifikasi pribadi."
            path="/notifications"
            request={request}
            render={(n, update) => (
              <Notification
                item={n}
                request={request}
                update={update}
                refresh={refresh}
              />
            )}
          />
        )}
      </div>
    </div>
  );
}

export default function Features({ request, detailId, user }) {
  return (
    <>
      <Detail
        key={detailId}
        request={request}
        detailId={detailId}
        user={user}
      />
      {user?.role === "admin" && <Admin request={request} />}
    </>
  );
}
