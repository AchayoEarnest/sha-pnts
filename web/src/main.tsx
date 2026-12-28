import { useCallback, useEffect, useState, FormEvent } from 'react'
import { createRoot } from 'react-dom/client'
import './style.css'
import { Settings } from './settings'
import { Settings as Cog } from 'lucide-react'
import { Casework } from './casework'
import { Bell, ClipboardPlus, HeartPulse, LayoutDashboard, LogOut, PanelLeft, Search, Users, ClipboardList } from 'lucide-react'
import { Admin } from './admin'
import { Management } from './management'
import { Ward, Alerts } from './ward'
import { api, label, values, Session } from './shared'
import { Find, Found } from './cases'

type Referral = { id: number; reference: string; status: string; preference: string; name: string;
  patient_number: string; admission_number: string; phone: string; department: string; created_at: string; assigned: string }

const STATUSES = ['AWAITING_VISIT', 'VISITED', 'PROCESSING', 'DOCUMENTATION_REQUIRED',
  'VERIFICATION_PENDING', 'COMPLETED', 'ESCALATED', 'DECLINED']
const Field = (p: React.InputHTMLAttributes<HTMLInputElement> & { title: string }) => {
  const { title, ...input } = p
  return <label>{title}<input required {...input} /></label>
}

function Login({ done }: { done: (s: Session) => void }) {
  const [error, setError] = useState('')
  return <form className="panel narrow login" onSubmit={e => {
    const v = values(e)
    api('/auth/login', null, 'POST', v).then(s => done({ ...s, username: v.username }), x => setError(x.message))
  }}>
    <span className="logo"><HeartPulse size={28} /></span>
    <h1>Welcome back</h1>
    <p className="muted">Sign in to SHA patient navigation.</p>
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
    <details>
      <summary>More details (optional)</summary>
      <div className="grid">
        <label>Middle name<input name="middle_name" /></label>
        <label>Date of birth<input name="date_of_birth" type="date" /></label>
        <label>Gender<select name="gender"><option value="">Not recorded</option>
          <option value="FEMALE">Female</option><option value="MALE">Male</option><option value="OTHER">Other</option></select></label>
        <label>Ward<input name="ward" /></label>
        <label>Alternative phone<input name="alt_phone" type="tel" placeholder="07XXXXXXXX" /></label>
        <label>Next of kin name<input name="kin_name" /></label>
        <label>Next of kin phone<input name="kin_phone" type="tel" placeholder="07XXXXXXXX" /></label>
      </div>
    </details>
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
  const [card, setCard] = useState(0)
  const [onlyMine, setOnlyMine] = useState(false)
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

  const cards: [string, string[]][] = [['All open', STATUSES.concat('NEW_REFERRAL', 'NOTIFICATION_SENT')],
    ['New', ['NEW_REFERRAL', 'NOTIFICATION_SENT', 'AWAITING_VISIT']], ['Being assisted', ['VISITED', 'PROCESSING']],
    ['Documents needed', ['DOCUMENTATION_REQUIRED']], ['Verification pending', ['VERIFICATION_PENDING']], ['Escalated', ['ESCALATED']]]
  const shown = rows.filter(r => cards[card][1].includes(r.status) && (!onlyMine || r.assigned === session.username) && `${r.name} ${r.patient_number} ${r.admission_number} ${r.reference}`
    .toLowerCase().includes(find.toLowerCase()))
  return <section className="panel wide">
    <h1>SHA desk</h1>
    <div className="cards">{cards.map(([title, list], i) =>
      <button key={title} type="button" className="card" aria-pressed={card === i} onClick={() => setCard(i)}>
        <span>{title}</span><strong>{rows.filter(r => list.includes(r.status)).length}</strong></button>)}</div>
    {alert && <p role="status" className="slip">{alert} <button onClick={() => setAlert('')}>Dismiss</button></p>}
    {error && <p role="alert" className="error">{error}</p>}
    <label><input type="checkbox" checked={onlyMine} onChange={e => setOnlyMine(e.target.checked)} /> Only my cases</label>
    <Field title="Search name or number" value={find} onChange={e => setFind(e.target.value)} required={false} />
    {!shown.length && <p>No referrals match this view.</p>}
    {shown.map(r => <article key={r.id} className={['NEW_REFERRAL', 'NOTIFICATION_SENT'].includes(r.status) ? 'new' : ''}>
      <div><strong>{r.name}</strong> {r.preference === 'ASSISTANCE' && '(needs advice)'}
        <p>{r.reference}, patient {r.patient_number}, admission {r.admission_number}, {r.department}</p>
        <p>{r.phone || 'No phone number'}, registered {new Date(r.created_at).toLocaleString('en-KE')}</p>
        <p>{r.assigned ? 'Assigned to ' + r.assigned : 'Unassigned'}</p></div>
      <span className="badge" data-s={r.status}>{label(r.status)}</span>
      <button onClick={() => setOpen(open === r.id ? undefined : r.id)}>Open case</button>
      {open === r.id && <Casework id={r.id} assigned={r.assigned} session={session} onChange={load} />}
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

type Page = { name: string; icon: typeof Bell; body: React.ReactNode }

function pages(s: Session): Page[] {
  if (s.role === 'clerk') return [{ name: 'Registration', icon: ClipboardPlus, body: <Clerk session={s} /> }]
  if (s.role === 'sha_officer') return [
    { name: 'Referral queue', icon: ClipboardList, body: <Desk session={s} /> },
    { name: 'Ward alerts', icon: Bell, body: <Alerts session={s} /> },
    { name: 'Find patient', icon: Search, body: <Find session={s} /> }]
  if (s.role === 'ward') return [{ name: 'Ward follow-up', icon: Bell, body: <Ward session={s} /> }]
  if (s.role === 'management') return [{ name: 'Dashboard', icon: LayoutDashboard, body: <Management session={s} /> }]
  return [{ name: 'Users', icon: Users, body: <Admin session={s} /> },
    { name: 'Settings', icon: Cog, body: <Settings session={s} /> }]
}

function Shell({ session, signOut }: { session: Session; signOut: () => void }) {
  const [page, setPage] = useState(0)
  const [small, setSmall] = useState(false)
  const list = pages(session)
  return <div className={small ? 'shell small' : 'shell'}>
    <aside>
      <div className="brand"><HeartPulse size={24} /><span>SHA-PNTS</span></div>
      <nav>{list.map(({ name, icon: Icon }, i) =>
        <button key={name} title={name} aria-current={page === i ? 'page' : undefined} onClick={() => setPage(i)}>
          <Icon size={18} /><span>{name}</span></button>)}</nav>
      <div className="user"><b>{session.username}</b><small>{label(session.role.toUpperCase())}</small></div>
      <button title="Collapse menu" aria-label="Collapse menu" onClick={() => setSmall(!small)}><PanelLeft size={18} /></button>
      <button title="Sign out" onClick={signOut}><LogOut size={18} /><span>Sign out</span></button>
    </aside>
    {/* Pages stay mounted so the queue keeps receiving live alerts. */}
    <main>{list.map((p, i) => <div key={p.name} hidden={page !== i}>{p.body}</div>)}</main>
  </div>
}

function App() {
  const [session, setSession] = useState<Session | null>(null)
  return session ? <Shell session={session} signOut={() => setSession(null)} />
    : <main className="center"><Login done={setSession} /></main>
}
createRoot(document.getElementById('root')!).render(<App />)
