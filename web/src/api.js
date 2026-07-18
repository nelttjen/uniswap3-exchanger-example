// Простой клиент API. Все запросы идут через vite-прокси /api -> localhost:8000
const BASE = '/api'

export function getStoredAuth() {
  try {
    return JSON.parse(localStorage.getItem('auth') || 'null')
  } catch {
    return null
  }
}

export function storeAuth(auth) {
  if (auth) localStorage.setItem('auth', JSON.stringify(auth))
  else localStorage.removeItem('auth')
}

async function rawRequest(path, { method = 'GET', body, token } = {}) {
  const headers = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (token) headers['Authorization'] = `Bearer ${token}`

  const res = await fetch(BASE + path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })

  let data = null
  const text = await res.text()
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = { message: text }
    }
  }

  if (!res.ok) {
    const err = new Error(data?.message || data?.status_code || `HTTP ${res.status}`)
    err.status = res.status
    err.data = data
    throw err
  }
  return data
}

// запрос с авторизацией: на 401 один раз пробуем refresh и повторяем
export async function apiRequest(path, opts = {}) {
  const auth = getStoredAuth()
  try {
    return await rawRequest(path, { ...opts, token: auth?.access_token })
  } catch (err) {
    if (err.status !== 401 || !auth?.refresh_token) throw err
    const refreshed = await rawRequest('/auth/refresh', {
      method: 'POST',
      body: { refresh_token: auth.refresh_token },
    })
    storeAuth(refreshed)
    return rawRequest(path, { ...opts, token: refreshed.access_token })
  }
}

// --- auth ---
export const login = (email, password) =>
  rawRequest('/auth/login', { method: 'POST', body: { email, password } })

export const register = (username, email, password) =>
  rawRequest('/auth/register', { method: 'POST', body: { username, email, password } })

// --- exchange ---
export const listTokens = (network) =>
  rawRequest(`/tokens?network=${encodeURIComponent(network)}`)

export const listExchanges = (address, network) =>
  rawRequest(`/tokens/${address}/exchanges?network=${encodeURIComponent(network)}`)

export const getQuote = (addressIn, addressOut, amount, network) =>
  rawRequest(
    `/tokens/${addressIn}/exchanges/${addressOut}/quote?network=${encodeURIComponent(network)}&amount=${encodeURIComponent(amount)}`,
  )

// --- orders ---
export const createOrder = (params) =>
  apiRequest('/orders', { method: 'POST', body: params })

export const getOrderPayment = (orderId) =>
  apiRequest(`/orders/${orderId}/payment`)

export const confirmQuote = (orderId, quote) =>
  apiRequest(`/orders/${orderId}/quote/confirm`, { method: 'POST', body: { quote } })

export const declineQuote = (orderId) =>
  apiRequest(`/orders/${orderId}/quote/decline`, { method: 'POST' })
