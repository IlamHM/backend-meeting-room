import React, { useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import './style.css';
import Features from './features.jsx';

const base = (import.meta.env.VITE_API_BASE_URL || '/api/v1').replace(/\/$/, '');
function App() {
  const [token,setToken] = useState('');
  const [detailId,setDetailId] = useState('');
  const [username,setUsername] = useState('');
  const [password,setPassword] = useState('');
  const [error,setError] = useState('');
  const [busy,setBusy] = useState(false);
  const [rooms,setRooms] = useState(null);
  const [start,setStart] = useState('');
  const [end,setEnd] = useState('');
  const [searched,setSearched] = useState(false);
  const [selected,setSelected] = useState([]);
  const [bookings,setBookings] = useState(null);
  const [bookingError,setBookingError] = useState('');
  const [bookingBusy,setBookingBusy] = useState(false);
  const [frequency,setFrequency] = useState('');
  const [count,setCount] = useState(2);
  const [message,setMessage] = useState('');
  const [bookingCursor,setBookingCursor] = useState(null);
  const [roomCursor,setRoomCursor] = useState(null);
  const searchGeneration = useRef(0);
  const pendingBookings = useRef(new Map());

  async function request(path, options = {}) {
    const response = await fetch(base + path, {...options, headers: {'Content-Type':'application/json', ...(token ? {Authorization:`Bearer ${token}`} : {}), ...options.headers}});
    let body;
    try { body = await response.json(); } catch { throw new Error(`Respons server tidak valid (${response.status}).`); }
    if (!response.ok) throw new Error(body?.error?.message || `Permintaan gagal (${response.status}).`);
    return body;
  }
  async function login(event) {
    event.preventDefault(); setBusy(true); setError('');
    try { const result = await request('/auth/login', {method:'POST',body:JSON.stringify({username,password})}); setToken(result.data.access_token); setPassword(''); }
    catch (e) { setError(e.message); } finally { setBusy(false); }
  }
  async function search(event) {
    event.preventDefault(); const generation = ++searchGeneration.current; setError(''); setRooms(null); setRoomCursor(null); setSelected([]); setSearched(true);
    if (!start || !end || new Date(start) >= new Date(end)) { setError('Waktu selesai harus setelah waktu mulai.'); return; }
    await loadRooms('', generation);
  }
  async function loadRooms(cursor, generation = searchGeneration.current) {
    setBusy(true);
    try {
      const query = new URLSearchParams({start:new Date(start).toISOString(),end:new Date(end).toISOString(), ...(cursor ? {cursor} : {})});
      const result = await request(`/rooms?${query}`);
      if (generation === searchGeneration.current) { setRooms(previous => cursor ? [...(previous || []), ...result.data] : result.data); setRoomCursor(result.meta?.next_cursor || null); }
    }
    catch(e) { if (generation === searchGeneration.current) setError(e.message); } finally { setBusy(false); }
  }
  async function loadBookings(cursor = '') {
    setBookingBusy(true); setBookingError('');
    try {
      const result = await request(`/bookings${cursor ? `?${new URLSearchParams({cursor})}` : ''}`);
      setBookings(previous => cursor ? [...(previous || []), ...result.data] : result.data);
      setBookingCursor(result.meta?.next_cursor || null);
    } catch (e) { setBookingError(e.message); } finally { setBookingBusy(false); }
  }
  async function createBooking(event) {
    event.preventDefault(); setBookingError(''); setMessage('');
    if (!selected.length || !rooms || !start || !end) { setBookingError('Cari dan pilih setidaknya satu ruang.'); return; }
    if (frequency && (!Number.isInteger(Number(count)) || count < 2 || count > 90)) { setBookingError('Jumlah perulangan harus antara 2 dan 90.'); return; }
    const payload = {allocations:selected.map(room_id => ({room_id,start:new Date(start).toISOString(),end:new Date(end).toISOString()})), ...(frequency ? {recurrence:{frequency,count:Number(count)}} : {})};
    const body = JSON.stringify(payload);
    if (!pendingBookings.current.has(body)) pendingBookings.current.set(body, crypto.randomUUID());
    const key = pendingBookings.current.get(body);
    setBookingBusy(true);
    try {
      await request('/bookings',{method:'POST',headers:{'Idempotency-Key':key},body});
      pendingBookings.current.delete(body);
      setSelected([]); setRooms(null); setSearched(false); setMessage('Booking dibuat. Cari ulang untuk memperbarui ketersediaan.');
      await loadBookings();
    } catch (e) { setBookingError(`${e.message} Retry dengan pilihan yang sama menggunakan key yang sama selama halaman ini terbuka. Periksa daftar booking sebelum mencoba lagi, terutama setelah halaman dimuat ulang atau 24 jam.`); } finally { setBookingBusy(false); }
  }
  async function bookingAction(id, action, payload) {
    setBookingBusy(true); setBookingError(''); setMessage('');
    try { await request(`/bookings/${encodeURIComponent(id)}/${action}`,{method:'POST',body:JSON.stringify(payload)}); setMessage('Perubahan booking berhasil.'); await loadBookings(); }
    catch(e) { setBookingError(e.message); } finally { setBookingBusy(false); }
  }
  return <><header><div className="wrap top"><a className="brand" href="#main"><span className="mark" aria-hidden="true">r.</span> ruang bersama</a>{token && <button className="outline" onClick={()=>{searchGeneration.current++;pendingBookings.current.clear();setRoomCursor(null);setToken('');setRooms(null);setBookings(null);setSelected([]);setSearched(false);setMessage('');setBookingError('');}}>Keluar</button>}</div></header><main className="wrap" id="main"><div className="intro"><p className="eyebrow">Ruang untuk ide yang lebih besar / 01</p><h1>Temukan ruang<br/>untuk bertemu.</h1><p>Dari diskusi singkat sampai ide besar, ada ruang untuk setiap cerita.</p></div>{error && <p className="error" role="alert">{error}</p>}{!token ? <section className="panel narrow"><h2>Masuk.</h2><form onSubmit={login}><label htmlFor="username">Nama pengguna</label><input id="username" autoComplete="username" required value={username} onChange={e=>setUsername(e.target.value)}/><label htmlFor="password">Kata sandi</label><input id="password" type="password" autoComplete="current-password" required value={password} onChange={e=>setPassword(e.target.value)}/><button className="button" disabled={busy}>{busy?'Memproses…':'Masuk →'}</button></form></section> : <><section className="search"><h2>Cari ruang yang pas.</h2><p>Pilih waktu pertemuan untuk melihat ketersediaan.</p><form onSubmit={search}><div className="fields"><div><label htmlFor="start">Mulai</label><input id="start" type="datetime-local" required value={start} onChange={e=>{searchGeneration.current++;setRoomCursor(null);setStart(e.target.value);setRooms(null);setSelected([]);setSearched(false);}}/></div><div><label htmlFor="end">Selesai</label><input id="end" type="datetime-local" required value={end} onChange={e=>{searchGeneration.current++;setRoomCursor(null);setEnd(e.target.value);setRooms(null);setSelected([]);setSearched(false);}}/></div><button className="button" disabled={busy}>{busy?'Mencari…':'Cari ruang →'}</button></div></form></section><section aria-labelledby="rooms-title"><div className="section-title"><p className="eyebrow">PILIH RUANGMU</p><h2 id="rooms-title">Ruang untuk setiap ide.</h2></div><div role="status">{busy?'Memuat ruang…':!searched?'Pilih waktu untuk mencari ruang.':rooms && rooms.length===0?'Tidak ada ruang tersedia.':null}</div><div className="rooms">{rooms?.map((room,i)=><article className="room" key={room.id}><div className="art"><span>{String(i+1).padStart(2,'0')} /</span></div><div className="room-body"><h3>{room.name}</h3><p>Hingga {room.capacity} orang</p><label><input type="checkbox" checked={selected.includes(room.id)} onChange={e=>setSelected(e.target.checked ? [...selected,room.id] : selected.filter(id=>id!==room.id))}/> Pilih ruang</label></div></article>)}</div>{roomCursor && <button type="button" className="outline" disabled={busy} onClick={()=>loadRooms(roomCursor)}>Muat ruang berikutnya</button>}{rooms?.length > 0 && <form className="panel booking-form" onSubmit={createBooking}><h2>Buat booking.</h2><p>Dipilih: {selected.length} ruang. Ketersediaan diperiksa kembali saat menyimpan.</p><label htmlFor="frequency">Perulangan</label><select id="frequency" value={frequency} onChange={e=>setFrequency(e.target.value)}><option value="">Sekali</option><option value="daily">Harian</option><option value="weekly">Mingguan</option></select>{frequency && <><label htmlFor="count">Jumlah occurrence, termasuk pertama (2–90)</label><input id="count" type="number" min="2" max="90" required value={count} onChange={e=>setCount(e.target.value)}/></>}<button className="button" disabled={bookingBusy || !selected.length}>{bookingBusy?'Memproses…':'Buat booking'}</button></form>}</section><section className="panel agenda" aria-labelledby="agenda-title"><h2 id="agenda-title">Booking kamu.</h2><p>Ambil daftar terbaru untuk melihat status dan tindakan.</p><button className="outline" disabled={bookingBusy} onClick={()=>loadBookings()}>Muat booking</button>{message && <p role="status">{message}</p>}{bookingError && <p className="error" role="alert">{bookingError}</p>}{bookingBusy && <p role="status">Memproses…</p>}{bookings && bookings.length===0 && <p>Belum ada booking.</p>}{bookings?.map(booking=><article className="booking" key={booking.id}><h3>Booking {booking.id}</h3><button className="outline" onClick={()=>setDetailId(booking.id)}>Lihat detail occurrence</button><p>Status: {booking.status}</p>{booking.allocations?.map(allocation=><div className="allocation" key={allocation.id}><p>Ruang {allocation.room_id} · {new Date(allocation.start).toLocaleString('id-ID')} – {new Date(allocation.end).toLocaleString('id-ID')} · {allocation.status}</p>{allocation.status==='booked' && <><button className="outline" disabled={bookingBusy} onClick={()=>bookingAction(booking.id,'check-in',{allocation_id:allocation.id})}>Check-in</button>{' '}<button className="outline" disabled={bookingBusy} onClick={()=>{if(window.confirm('Batalkan alokasi ruang ini?')) bookingAction(booking.id,'cancel',{allocation_ids:[allocation.id]});}}>Batalkan ruang</button></>}</div>)}</article>)}{bookingCursor && <button className="outline" disabled={bookingBusy} onClick={()=>loadBookings(bookingCursor)}>Muat lebih banyak</button>}</section><Features request={request} detailId={detailId} /></>}</main><footer><div className="wrap">ruang bersama · meeting room</div></footer></>;
}
createRoot(document.getElementById('root')).render(<App/>);
