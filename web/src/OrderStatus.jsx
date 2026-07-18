import { useEffect, useRef, useState } from 'react'
import { getOrderPayment, confirmQuote, declineQuote } from './api.js'
import { hasMetaMask, payOrder } from './eth.js'

const STATUS_LABELS = {
  created: 'Создан',
  waiting_payment: 'Ожидает оплаты',
  payment_found: 'Оплата найдена',
  approval_pending: 'Проверки (policy/risk)',
  approvals_collected: 'Проверки пройдены',
  swap_submitted: 'Своп отправлен',
  swap_confirmed: 'Своп подтверждён',
  payout_submitted: 'Выплата отправлена',
  paid: 'Выплачен ✅',
  quote_changed: 'Курс изменился — нужно решение',
  policy_rejected: 'Отклонён политикой ❌',
  risk_rejected: 'Отклонён риск-проверкой ❌',
  sign_rejected: 'Подпись отклонена ❌',
  refunding: 'Возврат средств…',
  refund: 'Средства возвращены',
  expired: 'Истёк ⏰',
  failed: 'Ошибка ❌',
  errored: 'Ошибка ❌',
}

const TERMINAL = new Set([
  'paid', 'policy_rejected', 'risk_rejected', 'sign_rejected',
  'refund', 'expired', 'failed', 'errored',
])

const FLOW = [
  'created', 'waiting_payment', 'payment_found', 'approval_pending',
  'approvals_collected', 'swap_submitted', 'swap_confirmed', 'payout_submitted', 'paid',
]

export default function OrderStatus({ orderId, onClose }) {
  const [info, setInfo] = useState(null)
  const [error, setError] = useState(null)
  const [payTx, setPayTx] = useState(null)
  const [busy, setBusy] = useState(false)
  const timerRef = useRef(null)

  // лонгпулинг раз в секунду, до терминального статуса
  useEffect(() => {
    let stopped = false
    const poll = async () => {
      try {
        const data = await getOrderPayment(orderId)
        if (stopped) return
        setInfo(data)
        setError(null)
        if (TERMINAL.has(data.status)) return
      } catch (err) {
        if (stopped) return
        setError(err.message)
      }
      timerRef.current = setTimeout(poll, 1000)
    }
    poll()
    return () => {
      stopped = true
      clearTimeout(timerRef.current)
    }
  }, [orderId])

  const pay = async () => {
    setBusy(true)
    setError(null)
    try {
      const txHash = await payOrder({
        network: info.network,
        tokenAddress: info.token_in_address,
        to: info.payment_address,
        amount: info.amount_in,
      })
      setPayTx(txHash)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  const onConfirmQuote = async () => {
    setBusy(true)
    setError(null)
    try {
      await confirmQuote(orderId, info.quote_amount)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  const onDeclineQuote = async () => {
    setBusy(true)
    setError(null)
    try {
      await declineQuote(orderId)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  if (!info) {
    return (
      <div className="card">
        <p>Загрузка заказа…</p>
        {error && <p className="error">{error}</p>}
      </div>
    )
  }

  const stepIndex = FLOW.indexOf(info.status)
  const isTerminal = TERMINAL.has(info.status)

  return (
    <div className="card">
      <h2>Заказ</h2>
      <p className="muted mono">{info.order_id}</p>

      <p className="status">
        Статус: <b>{STATUS_LABELS[info.status] || info.status}</b>
        {!isTerminal && <span className="spinner" />}
      </p>

      {stepIndex >= 0 && (
        <ol className="flow">
          {FLOW.map((s, i) => (
            <li key={s} className={i < stepIndex ? 'done' : i === stepIndex ? 'current' : ''}>
              {STATUS_LABELS[s]}
            </li>
          ))}
        </ol>
      )}

      <table className="details">
        <tbody>
          <tr>
            <td>Отдаёте</td>
            <td>{info.amount_in} {info.token_in_symbol}
              {info.amount_in_usdc && <span className="muted"> (≈ {info.amount_in_usdc} USDC)</span>}
            </td>
          </tr>
          <tr>
            <td>Получаете</td>
            <td>{info.quote_amount || info.amount_out} {info.token_out_symbol}
              {info.amount_out_usdc && <span className="muted"> (≈ {info.amount_out_usdc} USDC)</span>}
            </td>
          </tr>
          <tr>
            <td>Комиссия</td>
            <td>{info.commission_amount_percent} ({info.commission_percent}%) + {info.commission_amount_fixed} (фикс.)</td>
          </tr>
          <tr>
            <td>Ваш адрес</td>
            <td className="mono">{info.client_address}</td>
          </tr>
          {info.payment_address && (
            <tr>
              <td>Адрес оплаты</td>
              <td className="mono">{info.payment_address}</td>
            </tr>
          )}
        </tbody>
      </table>

      {info.status === 'waiting_payment' && info.payment_address && (
        <div className="payblock">
          <p>
            Переведите <b>{info.amount_in} {info.token_in_symbol}</b> на адрес{' '}
            <span className="mono">{info.payment_address}</span> в сети <b>{info.network}</b>.
          </p>
          {payTx ? (
            <p className="muted">Транзакция отправлена: <span className="mono">{payTx}</span> — ждём обнаружения…</p>
          ) : hasMetaMask() ? (
            <button onClick={pay} disabled={busy}>Оплатить через MetaMask</button>
          ) : (
            <p className="muted">MetaMask не найден — оплатите вручную из своего кошелька.</p>
          )}
        </div>
      )}

      {info.status === 'waiting_payment' && !info.payment_address && (
        <p className="muted">Ждём выдачи адреса оплаты…</p>
      )}

      {info.status === 'quote_changed' && (
        <div className="payblock">
          <p>
            Курс изменился. Новая сумма к получению:{' '}
            <b>{info.quote_amount} {info.token_out_symbol}</b> (была {info.initial_quote_amount}).
          </p>
          <div className="row">
            <button onClick={onConfirmQuote} disabled={busy}>Принять новый курс</button>
            <button onClick={onDeclineQuote} disabled={busy} className="secondary">Отказаться (возврат)</button>
          </div>
        </div>
      )}

      {error && <p className="error">{error}</p>}

      <p>
        <button className="link" onClick={onClose}>
          {isTerminal ? 'Новый заказ' : '← к форме заказа (заказ продолжит выполняться)'}
        </button>
      </p>
    </div>
  )
}
