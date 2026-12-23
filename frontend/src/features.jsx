import React, { useState, useEffect } from 'react';

const id = encodeURIComponent;
const local = value => { 
  const d = new Date(value); 
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 16); 
};
const stamp = value => value ? new Date(value).toLocaleString('id-ID') : '—';
const wire = value => new Date(value).toISOString();

function List({ title, path, request, render }) {
  const [items, setItems] = useState(null), [cursor, setCursor] = useState(null), [busy, setBusy] = useState(false), [error, setError] = useState('');
  async function load(next = '') {
    setBusy(true); setError('');
    try { 
      const r = await request(path + (next ? `?${new URLSearchParams({cursor:next})}` : '')); 
      setItems(old => next ? [...(old || []), ...r.data] : r.data); setCursor(r.meta?.next_cursor || null); 
    }
    catch (e) { 
      setError(e.message); 
    } finally { 
      setBusy(false); 
    }
  }
  return <section className="panel agenda">
    <h2>{title}</h2>
    <button 
      className="outline" 
      disabled={busy} 
      onClick={
        () => load()
      }
    > Muat daftar
    </button>
    { busy && <p role="status">Memuat…</p> }
    { error && <p className="error" role="alert">{error}</p> }
    { items?.length === 0 && <p>Belum ada data.</p> }
    { items?.map(item => <article className="booking" key={item.id}>{render(item, updated => setItems(old => old.map(x => x.id === updated.id ? updated : x)))}</article>) }
    { cursor && <button className="outline" disabled={busy} onClick={() => load(cursor)}>Muat lebih banyak</button> }
  </section>;
}

function Detail({ request, detailId }) {
  const [bookingId, setBookingId] = useState(''), [booking, setBooking] = useState(null), [allocation, setAllocation] = useState(''), [start, setStart] = useState(''), [end, setEnd] = useState(''), [room, setRoom] = useState('');
  const [candidates, setCandidates] = useState(null), [cursor, setCursor] = useState(null), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
  useEffect(() => {
    if (detailId) { 
      setBookingId(detailId); 
      setBusy(true); 
      setError(''); 
      setMessage(''); 
      setBooking(null); 
      setCandidates(null); 
      request('/bookings/' + id(detailId)).then(r => { 
        setBooking(r.data); setAllocation(''); 
      }).catch(e => setError(e.message)).finally(() => 
        setBusy(false)); 
    } 
  }, [detailId]);
  async function open(e) { 
    e.preventDefault(); 
    setBusy(true); 
    setError(''); 
    setMessage(''); 
    setBooking(null); 
    setCandidates(null); 
    try { 
      const r = await request(`/bookings/${id(bookingId)}`); 
      setBooking(r.data); 
      setAllocation(''); 
    } catch (e) { 
      setError(e.message); 
    } finally { 
      setBusy(false); 
    } 
  }
  function choose(value) { 
    setAllocation(value); 
    setCandidates(null); 
    const a = booking.allocations.find(x => x.id === value);
    setStart(a ? local(a.start) : '');
    setEnd(a ? local(a.end) : '');
    setRoom(a?.room_id || '');
  }
  async function recommend(next = '') { 
    setBusy(true);
    setError('');
    try { if (!allocation || !start || !end || new Date(start) >= new Date(end)) throw new Error('Pilih alokasi dan interval yang valid.');
      const q = new URLSearchParams({
        booking_id:booking.id,allocation_id:allocation,start:wire(start),end:wire(end),...(next ? {cursor:next} : {})
      }); 
      const r = await request(`/rooms/recommendations?${q}`); 
      setCandidates(old => next ? [...(old || []), ...r.data] : r.data); 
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
    setError(''); 
    setMessage(''); 
    try { 
      if (new Date(start) >= new Date(end)) 
        throw new Error('Waktu selesai harus setelah waktu mulai.'); 
      const r = await request(`/bookings/${id(booking.id)}`,{
        method:'PATCH',body:JSON.stringify({
          allocations:[{
            id:allocation,room_id:room,start:wire(start),end:wire(end)
          }]
        })
      }); 
      setBooking(r.data); setMessage('Reschedule berhasil.'); 
      setCandidates(null); 
    } catch (e) { 
      setError(`${e.message} Input tetap tersedia; periksa kembali ketersediaan.`); 
    } finally { 
      setBusy(false); 
    } 
  }
  return <section className="panel agenda">
    <h2>Detail occurrence.</h2>
    <form onSubmit={open}>
      <label htmlFor="booking-id">ID booking</label>
      <input id="booking-id" required value={bookingId} onChange={e => setBookingId(e.target.value)}/>
      <button className="outline spaced" disabled={busy}>Buka detail</button>
      </form>
      {busy && <p role="status">Memproses…</p>}
      {error && <p className="error" role="alert">{error}</p>}
      {message && <p role="status">{message}</p>}
      {booking && <>
      <p>Status: {booking.status}</p>{booking.allocations?.map(a => <p key={a.id}>Alokasi {a.id} · ruang {a.room_id} · {stamp(a.start)} – {stamp(a.end)} · {a.status}</p>)}
      <h3>Reschedule alokasi</h3>
      <form onSubmit={save}>
        <label htmlFor="allocation">Alokasi booked</label>
        <select id="allocation" required value={allocation} onChange={e => choose(e.target.value)}>
          <option value="">Pilih alokasi</option>
          {booking.allocations?.filter(a => a.status === 'booked').map(a => <option key={a.id} value={a.id}>{a.id} · {a.room_id}</option>)}
        </select>
        {allocation && <>
        <label htmlFor="res-start">Mulai baru</label>
        <input id="res-start" type="datetime-local" required value={start} onChange={e => {setStart(e.target.value);setCandidates(null);}}/>
        <label htmlFor="res-end">Selesai baru</label>
        <input id="res-end" type="datetime-local" required value={end} onChange={e => {setEnd(e.target.value);setCandidates(null);}}/>
        <button type="button" className="outline spaced" disabled={busy} onClick={() => recommend()}>Cek rekomendasi</button>
        <p>Rekomendasi bukan reservasi; konflik diperiksa saat menyimpan.</p>
        {candidates?.length === 0 && <p>Tidak ada ruang yang direkomendasikan.</p>}
        {candidates?.map(r => <p key={r.id}>{r.name} · kapasitas {r.capacity} · <button type="button" className="outline" onClick={() => setRoom(r.id)}>Pilih</button></p>)}
        {cursor && candidates && <button type="button" className="outline" disabled={busy} onClick={() => recommend(cursor)}>Muat rekomendasi berikutnya</button>}
        <label htmlFor="res-room">ID ruang pilihan (dapat diisi manual)</label>
        <input id="res-room" required value={room} onChange={e => setRoom(e.target.value)}/>
        <button className="button spaced" disabled={busy}>Simpan reschedule</button></>}
      </form>
      <List key={booking.id} title="Riwayat occurrence." path={`/bookings/${id(booking.id)}/history`} request={request} render={h => <>
        <p><strong>{h.action}</strong> · {stamp(h.occurred_at)}</p>
        <p>Aktor: {h.actor_id ?? 'Otomatis'} · Alokasi: {h.allocation_id ?? '—'}</p></>}/></>}
  </section>;
}

function Notification({ item, request, update }) {
  const [busy, setBusy] = useState(false), [error, setError] = useState('');
  async function mark() { setBusy(true); setError(''); try { const r = await request(`/notifications/${id(item.id)}`,{method:'PATCH',body:JSON.stringify({read:true})}); update(r.data); } catch (e) { setError(e.message); } finally { setBusy(false); } }
  return <><p><strong>{item.type}</strong> · {stamp(item.created_at)}</p><p>Booking: {item.booking_id ?? '—'} · {item.read_at ? `Dibaca ${stamp(item.read_at)}` : 'Belum dibaca'}</p>{!item.read_at && <button className="outline" disabled={busy} onClick={mark}>{busy ? 'Memproses…' : 'Tandai dibaca'}</button>}{error && <p className="error" role="alert">{error}</p>}</>;
}

function Admin({ request }) {
  const [rooms, setRooms] = useState(null), [cursor, setCursor] = useState(null), [selected, setSelected] = useState(''), [name, setName] = useState(''), [capacity, setCapacity] = useState(''), [start, setStart] = useState(''), [end, setEnd] = useState(''), [clear, setClear] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
  async function load(next = '') { setBusy(true); setError(''); try { const r = await request(`/rooms${next ? `?${new URLSearchParams({cursor:next})}` : ''}`); setRooms(old => next ? [...(old || []), ...r.data] : r.data); setCursor(r.meta?.next_cursor || null); } catch(e) { setError(e.message); } finally { setBusy(false); } }
  function edit(r) { setSelected(r.id); setName(r.name); setCapacity(r.capacity); setStart(r.inactive_period ? local(r.inactive_period.start) : ''); setEnd(r.inactive_period?.end ? local(r.inactive_period.end) : ''); setClear(false); }
  function reset() { setSelected(''); setName(''); setCapacity(''); setStart(''); setEnd(''); setClear(false); }
  async function save(e) { e.preventDefault(); setBusy(true); setError(''); setMessage(''); try { if (selected && !clear && end && (!start || new Date(end) <= new Date(start))) throw new Error('Akhir periode harus setelah awal.'); const body = {name,capacity:Number(capacity),...(selected && (clear ? {inactive_period:null} : start ? {inactive_period:{start:wire(start),end:end ? wire(end) : null}} : {}))}; const r = await request(selected ? `/rooms/${id(selected)}` : '/rooms',{method:selected ? 'PATCH' : 'POST',body:JSON.stringify(body)}); setMessage(`Tersimpan. Periode efektif dari API: ${r.data.inactive_period ? `${stamp(r.data.inactive_period.start)} – ${stamp(r.data.inactive_period.end)}` : 'tidak ada'}.`); edit(r.data); await load(); } catch(e) { setError(e.message); } finally { setBusy(false); } }
  return <section className="panel agenda"><h2>Kelola ruang (admin).</h2><p>Daftar tanpa interval mencakup ruang nonaktif. Akses perubahan ditentukan server.</p><button className="outline" disabled={busy} onClick={() => load()}>Muat ruang</button>{busy && <p role="status">Memproses…</p>}{error && <p className="error" role="alert">{error}</p>}{message && <p role="status">{message}</p>}{rooms?.length === 0 && <p>Belum ada ruang.</p>}{rooms?.map(r => <article className="booking" key={r.id}><h3>{r.name}</h3><p>Kapasitas {r.capacity} · ID {r.id}</p><p>Periode nonaktif efektif: {r.inactive_period ? `${stamp(r.inactive_period.start)} – ${r.inactive_period.end ? stamp(r.inactive_period.end) : 'tanpa akhir diketahui'}` : 'tidak ada'}</p><button className="outline" onClick={() => edit(r)}>Ubah {r.name}</button></article>)}{cursor && <button className="outline" disabled={busy} onClick={() => load(cursor)}>Muat lebih banyak</button>}<form onSubmit={save}><h3>{selected ? `Ubah ruang ${selected}` : 'Buat ruang'}</h3><label htmlFor="room-name">Nama</label><input id="room-name" required value={name} onChange={e => setName(e.target.value)}/><label htmlFor="capacity">Kapasitas</label><input id="capacity" type="number" min="1" step="1" required value={capacity} onChange={e => setCapacity(e.target.value)}/>{selected && <><label htmlFor="inactive-start">Awal nonaktif</label><input id="inactive-start" type="datetime-local" disabled={clear} value={start} onChange={e => setStart(e.target.value)}/><label htmlFor="inactive-end">Akhir nonaktif (kosong jika belum diketahui)</label><input id="inactive-end" type="datetime-local" disabled={clear} value={end} onChange={e => setEnd(e.target.value)}/><label><input type="checkbox" checked={clear} onChange={e => setClear(e.target.checked)}/> Hapus periode nonaktif</label></>}<button className="button spaced" disabled={busy}>Simpan</button>{selected && <button type="button" className="outline spaced" onClick={reset}>Buat ruang baru</button>}</form></section>;
}

export default function Features({request, detailId}) { return <><Detail request={request} detailId={detailId}/><List title="Notifikasi pribadi." path="/notifications" request={request} render={(n, update) => <Notification item={n} request={request} update={update}/>}/><Admin request={request}/></>; }
