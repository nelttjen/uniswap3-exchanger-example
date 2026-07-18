import { useState } from 'react'
import { login, register } from './api.js'

export default function Auth({ onAuth }) {
  const [mode, setMode] = useState('login')
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e) => {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      const result =
        mode === 'login'
          ? await login(email, password)
          : await register(username, email, password)
      onAuth(result)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="card">
      <div className="tabs">
        <button className={mode === 'login' ? 'tab active' : 'tab'} onClick={() => setMode('login')}>
          Вход
        </button>
        <button className={mode === 'register' ? 'tab active' : 'tab'} onClick={() => setMode('register')}>
          Регистрация
        </button>
      </div>

      <form onSubmit={submit}>
        {mode === 'register' && (
          <label>
            Логин
            <input value={username} onChange={(e) => setUsername(e.target.value)} required minLength={4} />
          </label>
        )}
        <label>
          {mode === 'login' ? 'Email или логин' : 'Email'}
          <input value={email} onChange={(e) => setEmail(e.target.value)} required />
        </label>
        <label>
          Пароль
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            minLength={6}
          />
        </label>

        {error && <p className="error">{error}</p>}

        <button type="submit" disabled={busy}>
          {mode === 'login' ? 'Войти' : 'Зарегистрироваться'}
        </button>
      </form>
    </div>
  )
}
