import { FormEvent } from 'react'

export type Session = { username?: string; token: string; role: string }

export const label = (s: string) => (s[0] + s.slice(1).toLowerCase()).replace(/_/g, ' ')

export async function api(path: string, s: Session | null, method = 'GET', body?: unknown) {
  const res = await fetch('/api/v1' + path, {
    method,
    headers: s ? { Authorization: 'Bearer ' + s.token } : {},
    body: body ? JSON.stringify(body) : undefined,
  })
  if (res.status === 401 && s) { location.reload() } // session expired: sign in again
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || 'The server could not be reached. Try again.')
  return data
}
export const values = (e: FormEvent<HTMLFormElement>) => {
  e.preventDefault()
  return Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>
}
