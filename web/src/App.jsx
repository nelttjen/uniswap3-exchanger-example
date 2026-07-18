import { useState } from 'react'
import { getStoredAuth, storeAuth } from './api.js'
import Auth from './Auth.jsx'
import NewOrder from './NewOrder.jsx'
import OrderStatus from './OrderStatus.jsx'

export default function App() {
  const [auth, setAuth] = useState(getStoredAuth())
  const [orderId, setOrderId] = useState(localStorage.getItem('order_id') || null)

  const handleAuth = (result) => {
    storeAuth(result)
    setAuth(result)
  }

  const logout = () => {
    storeAuth(null)
    setAuth(null)
  }

  const openOrder = (id) => {
    localStorage.setItem('order_id', id)
    setOrderId(id)
  }

  const closeOrder = () => {
    localStorage.removeItem('order_id')
    setOrderId(null)
  }

  if (!auth) {
    return (
      <div className="container">
        <h1>Crypto Exchanger</h1>
        <Auth onAuth={handleAuth} />
      </div>
    )
  }

  return (
    <div className="container">
      <header className="topbar">
        <h1>Crypto Exchanger</h1>
        <div>
          <span className="muted">{auth.user?.username || auth.user?.email}</span>{' '}
          <button className="link" onClick={logout}>выйти</button>
        </div>
      </header>

      {orderId ? (
        <OrderStatus orderId={orderId} onClose={closeOrder} />
      ) : (
        <NewOrder onCreated={openOrder} />
      )}
    </div>
  )
}
