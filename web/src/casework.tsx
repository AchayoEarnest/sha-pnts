import { useState } from 'react'
import { api, values, Session } from './shared'
import { History } from './cases'

export function Casework({ id, assigned, session, onChange }:
  { id: number; assigned: string; session: Session; onChange: () => void }) {
  const [version, setVersion] = useState(0)
  const [error, setError] = useState('')
  const done = () => { setError(''); setVersion(v => v + 1); onChange() }
  const fail = (x: Error) => setError(x.message)
  const mine = assigned === session.username
  return <div style={{ width: '100%' }}>
    <button type="button" onClick={() => api(`/sha/referrals/${id}/assign`, session, 'POST', { mine: !mine }).then(done, fail)}>
      {mine ? 'Release case' : assigned ? `Take over from ${assigned}` : 'Take case'}</button>
    <form className="grid" onSubmit={e => {
      const form = e.currentTarget
      api(`/sha/referrals/${id}/interactions`, session, 'POST', values(e)).then(() => { form.reset(); done() }, fail)
    }}>
      <label>Contact type<select name="kind">
        <option value="CALL">Phone call</option><option value="VISIT">Desk visit</option>
        <option value="ASSISTANCE">Assistance given</option><option value="NOTE">Note</option></select></label>
      <label>What happened<input name="notes" required maxLength={1000} /></label>
      <button>Add to history</button>
    </form>
    {error && <p role="alert" className="error">{error}</p>}
    <History key={version} id={id} session={session} />
  </div>
}
