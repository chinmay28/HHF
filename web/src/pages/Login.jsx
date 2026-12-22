import { useState } from 'react'
import { api } from '../api.js'

// Login asks for the password. It is shown only when one has been set (in
// Settings, or by whoever started the server) and this browser has no
// session yet.
export default function Login({ onDone }) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState(null)
  const [busy, setBusy] = useState(false)
  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.post('/api/login', { password })
      onDone()
    } catch (err) {
      setError(err.status === 401 ? 'That password is not right.' : err.message)
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="card stack login" onSubmit={submit}>
      <h2>Sign in</h2>
      <label>
        Password
        <input type="password" value={password} autoComplete="current-password" autoFocus onChange={(e) => setPassword(e.target.value)} />
      </label>
      {error && <p className="error" role="alert">{error}</p>}
      <button type="submit" disabled={busy || !password}>Sign in</button>
    </form>
  )
}
