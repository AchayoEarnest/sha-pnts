import { useCallback, useEffect, useState, FormEvent } from 'react'
import { createRoot } from 'react-dom/client'
import './style.css'
import { Admin } from './admin'
import { Management } from './management'
import { Ward, Alerts } from './ward'
import { api, label, values, Session } from './shared'
import { Find, History, Found } from './cases'

type Referral = { id: number; reference: string; status: string; preference: string; name: string;
  patient_number: string; admission_number: string; phone: string; department: string; created_at: string }

const STATUSES = ['AWAITING_VISIT', 'VISITED', 'PROCESSING', 'DOCUMENTATION_REQUIRED',
  'VERIFICATION_PENDING', 'COMPLETED', 'ESCALATED', 'DECLINED']
const Field = (p: React.InputHTMLAttributes<HTMLInputElement> & { title: string }) => {
  const { title, ...input } = p
  return <label>{title}<input required {...input} /></label>
}

function Login({ done }: { done: (s: Session) => void }) {
  const [error, setError] = useState('')
  return <form className="panel narrow" onSubmit={e => {
    api('/auth/login', null, 'POST', values(e)).then(done, x => setError(x.message))
  }}>
    <h1>Sign in</h1>
    <Field title="Username" name="username" autoComplete="username" />
    <Field title="Password" name="password" type="password" autoComplete="current-password" />
    {error && <p role="alert" className="error">{error}</p>}
    <button>Sign in</button>
  </form>
}

const CHOICES = [
  ['SHA', 'I intend to use SHA', 'Subject to eligibility, benefits and authorization requirements.'],
  ['CASH', 'Cash or private payment', 'I will use a non-SHA payment arrangement.'],
  ['ASSISTANCE', 'Not sure, I need help', 'I would like help understanding my payment options.'],
]

function Register({ session, from }: { session: Session; from?: Found }) {
  const [pref, setPref] = useState('')
  const [result, setResult] = useState<{ ok: boolean; text: string }>()
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent<HTMLFormElement>) => {
    const form = e.currentTarget
    const v = values(e)
    setBusy(true)
    try {
      const r = await api('/admissions', session, 'POST', { ...v, sms_consent: v.sms_consent === 'on' })
      setResult({ ok: true, text: r.referral_reference
        ? `Registered. Reference ${r.referral_reference}. Direct the patient to the SHA office in the hospital.`
        : 'Registered for cash or private payment.' })
      form.reset(); setPref('')
    } catch (x) { setResult({ ok: false, text: (x as Error).message }) }
    setBusy(false)
  }
  return <form className="panel" onSubmit={submit} onInput={() => setResult(undefined)}>
    <h1>Register admission</h1>
    <div className="grid">
      <Field title="Patient number" name="patient_number" defaultValue={from?.patient_number} />
      <Field title="Admission number" name="admission_number" />
      <Field title="First name" name="first_name" defaultValue={from?.first_name} />
      <Field title="Last name" name="last_name" defaultValue={from?.last_name} />
      <Field title="Mobile number" name="phone" type="tel" defaultValue={from?.phone} required={false}
        pattern="(\+254|0)[17][0-9]{8}" placeholder="07XXXXXXXX" />
      <Field title="Department" name="department" defaultValue={from?.department} />
    </div>
    <fieldset>
      <legend>How would you like to pay for your hospital services?</legend>
      <div className="grid three">
        {CHOICES.map(([value, title, text]) => <label key={value} className="choice">
          <input type="radio" name="preference" value={value} required
            checked={pref === value} onChange={() => setPref(value)} />
          <strong>{title}</strong><span>{text}</span>
        </label>)}
      </div>
    </fieldset>
    {pref && pref !== 'CASH' && <>
      <p className="notice">Please visit the SHA office within this hospital. Choosing SHA does not confirm cover.</p>
      <label className="check"><input type="checkbox" name="sms_consent" />
        The patient agrees to receive SMS messages about this request. Care does not depend on agreeing.</label>
    </>}
    {result && <p role="status" className={result.ok ? 'slip' : 'error'}>{result.text}</p>}
    <button disabled={busy}>Register admission</button>
  </form>
}

function Desk({ session }: { session: Session }) {
  const [rows, setRows] = useState<Referral[]>([])
  const [find, setFind] = useState('')
  const [open, setOpen] = useState<number>()
  const [alert, setAlert] = useState('')
  const [error, setError] = useState('')
  const load = useCallback(() => api('/sha/referrals', session)
    .then(r => { setRows(r); setError('') }, x => setError(x.message)), [session])

  useEffect(() => {
    const stop = new AbortController()
    const listen = async () => {
      while (!stop.signal.aborted) {
        try {
          const res = await fetch('/api/v1/sha/events',
            { headers: { Authorization: 'Bearer ' + session.token }, signal: stop.signal })
          if (res.status === 401) location.reload()
          await load() // catch anything missed while disconnected
          const reader = res.body!.getReader()
          for (;;) {
            const { done, value } = await reader.read()
            if (done) break
            const found = new TextDecoder().decode(value).match(/SHA-\d{4}-\d+/)
            if (found) { setAlert('Attention needed: ' + found[0]); load() }
          }
        } catch { /* reconnect below */ }
        await new Promise(r => setTimeout(r, 3000))
      }
    }
    load()
    listen()
    return () => stop.abort()
  }, [session, load])

  const shown = rows.filter(r => `${r.name} ${r.patient_number} ${r.admission_number} ${r.reference}`
    .toLowerCase().includes(find.toLowerCase()))
  return <section className="panel wide">
    <h1>SHA desk: {rows.length} open</h1>
    {alert && <p role="status" className="slip">{alert} <button onClick={() => setAlert('')}>Dismiss</button></p>}
    {error && <p role="alert" className="error">{error}</p>}
    <Field title="Search name or number" value={find} onChange={e => setFind(e.target.value)} required={false} />
    {!shown.length && <p>No open referrals to show.</p>}
    {shown.map(r => <article key={r.id} className={['NEW_REFERRAL', 'NOTIFICATION_SENT'].includes(r.status) ? 'new' : ''}>
      <div><strong>{r.name}</strong> {r.preference === 'ASSISTANCE' && '(needs advice)'}
        <p>{r.reference}, patient {r.patient_number}, admission {r.admission_number}, {r.department}</p>
        <p>{r.phone || 'No phone number'}, registered {new Date(r.created_at).toLocaleString('en-KE')}</p></div>
      <span className="badge">{label(r.status)}</span>
      <button onClick={() => setOpen(open === r.id ? undefined : r.id)}>Update or view history</button>
      {open === r.id && <History id={r.id} session={session} />}
      {open === r.id && <form onSubmit={e => {
        api(`/sha/referrals/${r.id}/status`, session, 'PUT', values(e))
          .then(() => { setOpen(undefined); load() }, x => setError(x.message))
      }}>
        <label>New status<select name="status">{STATUSES.map(s => <option key={s} value={s}>{label(s)}</option>)}</select></label>
        <Field title="Notes" name="notes" />
        <button>Save status</button>
      </form>}
    </article>)}
  </section>
}

function Clerk({ session }: { session: Session }) {
  const [from, setFrom] = useState<{ p: Found; n: number }>()
  return <>
    <Register key={from?.n} session={session} from={from?.p} />
    <Find session={session} onAdmit={p => { setFrom({ p, n: Date.now() }); window.scrollTo(0, 0) }} />
  </>
}

function App() {
  const [session, setSession] = useState<Session | null>(null)
  return <>
    <header><b>SHA patient navigation</b>{session && <button onClick={() => setSession(null)}>Sign out</button>}</header>
    <main>{!session ? <Login done={setSession} />
      : session.role === 'clerk' ? <Clerk session={session} />
      : session.role === 'sha_officer' ? <><Alerts session={session} /><Desk session={session} /><Find session={session} /></>
      : session.role === 'ward' ? <Ward session={session} />
      : session.role === 'management' ? <Management session={session} />
      : session.role === 'admin' ? <Admin session={session} />
      : <p>This role has no screen yet.</p>}</main>
  </>
}
createRoot(document.getElementById('root')!).render(<App />)
