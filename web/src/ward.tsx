import { useCallback, useEffect, useState } from 'react'
import { api, label, values, Session } from './shared'

type Row = { id: number; name: string; admission_number: string; department: string;
  reference: string; status: string; note: string; at: string }

function useList(path: string, session: Session) {
  const [rows, setRows] = useState<Row[]>([])
  const [error, setError] = useState('')
  const load = useCallback(() => api(path, session).then(r => { setRows(r); setError('') }, x => setError(x.message)), [path, session])
  useEffect(() => { load(); const t = setInterval(load, 15000); return () => clearInterval(t) }, [load])
  return { rows, error, setError, load }
}

export function Ward({ session }: { session: Session }) {
  const { rows, error, setError, load } = useList('/ward/patients', session)
  const [done, setDone] = useState('')
  return <section className="panel wide">
    <h1>Ward follow-up</h1>
    <p>These flags help the SHA desk follow up. They never delay treatment or discharge.</p>
    {done && <p role="status" className="slip">{done}</p>}
    {error && <p role="alert" className="error">{error}</p>}
    {!rows.length && <p>No open SHA cases in your department.</p>}
    {rows.map(r => <article key={r.id}>
      <div><strong>{r.name}</strong><p>{r.admission_number}, {r.reference}, {label(r.status)}</p>
        {r.note && <p>Last ward action: {label(r.note)}</p>}</div>
      <form onSubmit={e => {
        const action = (e.nativeEvent as SubmitEvent).submitter!.getAttribute('value')
        const form = e.currentTarget
        api(`/admissions/${r.id}/ward-actions`, session, 'POST', { ...values(e), action })
          .then(() => { setDone(`Recorded for ${r.name}.`); form.reset(); load() }, x => setError(x.message))
      }}>
        <label>Remarks (optional)<input name="remarks" maxLength={500} /></label>
        <button value="REMINDED">Remind patient to visit SHA desk</button>{' '}
        <button value="ASSISTANCE">Ask SHA desk for help</button>{' '}
        <button value="DISCHARGE">Flag approaching discharge</button>
      </form>
    </article>)}
  </section>
}

export function Alerts({ session }: { session: Session }) {
  const { rows, error, setError, load } = useList('/discharge/alerts', session)
  return <section className="panel wide">
    <h2>Ward alerts: {rows.length}</h2>
    {error && <p role="alert" className="error">{error}</p>}
    {rows.map(r => <article key={r.id} className={r.note === 'DISCHARGE' ? 'new' : ''}>
      <div><strong>{r.name}</strong> {r.note === 'DISCHARGE' ? 'is approaching discharge' : 'needs help'}
        <p>{r.department}, {r.reference}, {label(r.status)}</p></div>
      <form onSubmit={e => {
        api(`/discharge/alerts/${r.id}/resolve`, session, 'PUT', values(e)).then(load, x => setError(x.message))
      }}>
        <label>Action taken, or reason it remains open<input name="resolution" required /></label>
        <button>Close alert</button>
      </form>
    </article>)}
  </section>
}
