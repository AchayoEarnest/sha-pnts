import { useEffect, useState } from 'react'
import { api, values, Session } from './shared'

export function Settings({ session }: { session: Session }) {
  const [data, setData] = useState<{ coordinator_phone: string; reminder_hours: string }>()
  const [message, setMessage] = useState<{ ok: boolean; text: string }>()
  const fail = (x: Error) => setMessage({ ok: false, text: x.message })
  useEffect(() => { api('/settings', session).then(setData, fail) }, [])
  return <section className="panel">
    <h1>Notification settings</h1>
    {message && <p role="status" className={message.ok ? 'slip' : 'error'}>{message.text}</p>}
    {data && <form onSubmit={e => {
      api('/settings', session, 'PUT', values(e)).then(() => setMessage({ ok: true, text: 'Settings saved.' }), fail)
    }}>
      <label>Discharge coordinator phone (leave empty to turn off)
        <input name="coordinator_phone" type="tel" defaultValue={data.coordinator_phone} placeholder="07XXXXXXXX" /></label>
      <label>Remind patients after (hours, empty for the default)
        <input name="reminder_hours" type="number" min={1} max={72} defaultValue={data.reminder_hours} /></label>
      <button>Save settings</button>
    </form>}
  </section>
}
