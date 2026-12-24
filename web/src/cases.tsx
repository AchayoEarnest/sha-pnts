import { useEffect, useState, FormEvent } from 'react'
import { api, label, values, Session } from './shared'

export type Found = { admission_id: number; referral_id: number; first_name: string; last_name: string;
  patient_number: string; phone: string; admission_number: string; department: string;
  preference: string; reference: string; status: string }

export function History({ id, session }: { id: number; session: Session }) {
  const [items, setItems] = useState<{ at: string; by: string; event: string; notes: string }[]>([])
  const [error, setError] = useState('')
  useEffect(() => {
    api(`/sha/referrals/${id}/history`, session).then(setItems, x => setError(x.message))
  }, [id, session])
  return <ol style={{ width: '100%' }}>{error && <li className="error">{error}</li>}
    {items.map((h, i) => <li key={i}>{new Date(h.at).toLocaleString('en-KE')}: {label(h.event)} by {h.by}. {h.notes}</li>)}</ol>
}

export function Find({ session, onAdmit }: { session: Session; onAdmit?: (p: Found) => void }) {
  const [rows, setRows] = useState<Found[]>()
  const [q, setQ] = useState('')
  const [open, setOpen] = useState<number>()
  const [error, setError] = useState('')
  const load = () => api('/patients/search', session, 'POST', { q })
    .then(r => { setRows(r); setError('') }, x => setError(x.message))
  const change = (id: number) => (e: FormEvent<HTMLFormElement>) => {
    api(`/admissions/${id}/payment-preference`, session, 'PUT', values(e))
      .then(() => { setOpen(undefined); load() }, x => setError(x.message))
  }
  return <section className="panel wide">
    <h2>Find a patient</h2>
    <form onSubmit={e => { e.preventDefault(); load() }}>
      <label>Name, phone, patient or admission number
        <input required minLength={3} value={q} onChange={e => setQ(e.target.value)} /></label>
      <button>Search</button>
    </form>
    {error && <p role="alert" className="error">{error}</p>}
    {rows && !rows.length && <p>No patient matches that search.</p>}
    {rows?.map(r => <article key={r.admission_id}>
      <div><strong>{r.first_name} {r.last_name}</strong>
        <p>{r.patient_number}, admission {r.admission_number}, {r.department}</p>
        <p>Payment: {label(r.preference)}{r.reference && `, ${r.reference}: ${label(r.status)}`}</p></div>
      {onAdmit && <button onClick={() => onAdmit(r)}>New admission</button>}
      <button onClick={() => setOpen(open === r.admission_id ? undefined : r.admission_id)}>Details</button>
      {open === r.admission_id && <>
        <form onSubmit={change(r.admission_id)}>
          <label>Change payment to<select name="preference">
            <option value="SHA">SHA</option><option value="CASH">Cash or private</option>
            <option value="ASSISTANCE">Needs help</option></select></label>
          <label>Reason<input name="reason" required /></label>
          <button>Save change</button>
        </form>
        {session.role === 'sha_officer' && r.referral_id > 0 && <History id={r.referral_id} session={session} />}
      </>}
    </article>)}
  </section>
}
