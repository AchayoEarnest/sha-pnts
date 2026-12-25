import { useEffect, useState } from 'react'
import { api, label, values, Session } from './shared'

type User = { id: number; username: string; role: string; department: string; active: boolean }

export function Admin({ session }: { session: Session }) {
  const [users, setUsers] = useState<User[]>([])
  const [error, setError] = useState('')
  const fail = (x: Error) => setError(x.message)
  const load = () => api('/users', session).then(u => { setUsers(u); setError('') }, fail)
  useEffect(() => { load() }, [])
  return <section className="panel wide">
    <h1>User management</h1>
    {error && <p role="alert" className="error">{error}</p>}
    <form className="grid" onSubmit={e => {
      const form = e.currentTarget
      api('/users', session, 'POST', values(e)).then(() => { form.reset(); load() }, fail)
    }}>
      <label>Username<input name="username" required autoComplete="off" /></label>
      <label>Password (10 or more characters)<input name="password" type="password" minLength={10} required autoComplete="new-password" /></label>
      <label>Role<select name="role">{['clerk', 'sha_officer', 'ward', 'management', 'admin'].map(r =>
        <option key={r} value={r}>{label(r.toUpperCase())}</option>)}</select></label>
      <label>Department (ward staff)<input name="department" /></label>
      <button>Add user</button>
    </form>
    {users.map(u => <article key={u.id}>
      <div><strong>{u.username}</strong><p>{label(u.role.toUpperCase())} {u.department}</p></div>
      <span className="badge">{u.active ? 'Active' : 'Disabled'}</span>
      <button onClick={() => api(`/users/${u.id}/active`, session, 'PUT', { active: !u.active }).then(load, fail)}>
        {u.active ? 'Disable' : 'Enable'}</button>
    </article>)}
  </section>
}
