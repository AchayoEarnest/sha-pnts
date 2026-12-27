import { useEffect, useState } from 'react'
import { label, Session, api } from './shared'

type Report = { totals: Record<string, number | null> } & Record<string, Record<string, number>>

export function Management({ session }: { session: Session }) {
  const [filter, setFilter] = useState({ from: '', to: '', department: '' })
  const [data, setData] = useState<Report>()
  const [error, setError] = useState('')
  const query = '?' + new URLSearchParams(filter)
  useEffect(() => {
    api('/dashboard/management' + query, session).then(d => { setData(d); setError('') }, x => setError(x.message))
  }, [query, session])
  const download = async () => {
    const res = await fetch('/api/v1/reports/unresolved-cases' + query, { headers: { Authorization: 'Bearer ' + session.token } })
    if (!res.ok) return setError('The export failed. Sign in again and retry.')
    const link = document.createElement('a')
    link.href = URL.createObjectURL(await res.blob())
    link.download = 'unresolved-cases.csv'
    link.click()
    URL.revokeObjectURL(link.href)
  }
  return <section className="panel wide">
    <h1>Management dashboard</h1>
    <p>Shows the last 30 days unless you pick dates.</p>
    <div className="grid three">
      {(['from', 'to', 'department'] as const).map(k => <label key={k}>{label(k.toUpperCase())}
        <input type={k === 'department' ? 'text' : 'date'} value={filter[k]}
          onChange={e => setFilter({ ...filter, [k]: e.target.value })} /></label>)}
    </div>
    <button onClick={download}>Download unresolved cases (CSV)</button>{' '}
    <button onClick={() => window.print()}>Print / Save as PDF</button>
    {error && <p role="alert" className="error">{error}</p>}
    {data && <>
      <div className="grid three">{Object.entries(data.totals).map(([k, v]) =>
        <p key={k} className="stat">{k}<strong>{v ?? 'No data'}</strong></p>)}</div>
      {['By status', 'By department', 'Referrals by day'].map(title => {
        const entries = Object.entries(data[title])
        const max = Math.max(1, ...entries.map(e => e[1]))
        return <div key={title}><h2>{title}</h2>{!entries.length && <p>No referrals in this period.</p>}
          {entries.map(([k, n]) => <label key={k}>{title === 'By status' ? label(k) : k}: {n}
            <meter value={n} max={max} style={{ width: '100%' }} /></label>)}</div>
      })}
    </>}
  </section>
}
