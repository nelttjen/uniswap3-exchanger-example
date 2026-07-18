import { useEffect, useState } from 'react'
import { listTokens, listExchanges, getQuote, createOrder } from './api.js'
import { hasMetaMask, connectWallet } from './eth.js'

const NETWORKS = ['eth-sepolia', 'base-sepolia']
const SLIPPAGE_OPTIONS = ['0.5', '1', '2', '5']

export default function NewOrder({ onCreated }) {
  const [network, setNetwork] = useState(NETWORKS[0])
  const [tokens, setTokens] = useState([])
  const [tokenIn, setTokenIn] = useState('')
  const [exchanges, setExchanges] = useState([])
  const [tokenOut, setTokenOut] = useState('')
  const [amount, setAmount] = useState('')
  const [wallet, setWallet] = useState(localStorage.getItem('wallet') || '')
  const [slippage, setSlippage] = useState(SLIPPAGE_OPTIONS[0])
  const [walletType, setWalletType] = useState('eoa')
  const [quote, setQuote] = useState(null)
  const [error, setError] = useState(null)
  const [busy, setBusy] = useState(false)

  // токены сети
  useEffect(() => {
    setTokens([])
    setTokenIn('')
    listTokens(network)
      .then(setTokens)
      .catch((err) => setError(err.message))
  }, [network])

  // доступные направления обмена для выбранного токена
  useEffect(() => {
    setExchanges([])
    setTokenOut('')
    if (!tokenIn) return
    listExchanges(tokenIn, network)
      .then(setExchanges)
      .catch((err) => setError(err.message))
  }, [tokenIn, network])

  // котировка с дебаунсом
  useEffect(() => {
    setQuote(null)
    setError(null)
    if (!tokenIn || !tokenOut || !amount || Number(amount) <= 0) return
    const t = setTimeout(() => {
      getQuote(tokenIn, tokenOut, amount, network)
        .then(setQuote)
        .catch((err) => setError(err.message))
    }, 400)
    return () => clearTimeout(t)
  }, [tokenIn, tokenOut, amount, network])

  const useMetaMaskAddress = async () => {
    try {
      const account = await connectWallet()
      setWallet(account)
    } catch (err) {
      setError(err.message)
    }
  }

  const submit = async (e) => {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      localStorage.setItem('wallet', wallet)
      const result = await createOrder({
        token_address_in: tokenIn,
        token_address_out: tokenOut,
        network,
        wallet_address: wallet,
        amount,
        quoted_amount_shown: quote.result_amount,
        slippage_tolerance: slippage,
        payment_wallet_type: walletType,
      })
      onCreated(result.order_id)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  const symbolOf = (address) => tokens.find((t) => t.address === address)?.name || ''

  return (
    <div className="card">
      <h2>Новый заказ</h2>
      <form onSubmit={submit}>
        <label>
          Сеть
          <select value={network} onChange={(e) => setNetwork(e.target.value)}>
            {NETWORKS.map((n) => (
              <option key={n} value={n}>{n}</option>
            ))}
          </select>
        </label>

        <label>
          Отдаёте
          <select value={tokenIn} onChange={(e) => setTokenIn(e.target.value)} required>
            <option value="">— выберите токен —</option>
            {tokens.map((t) => (
              <option key={t.address} value={t.address}>{t.name}</option>
            ))}
          </select>
        </label>

        <label>
          Получаете
          <select value={tokenOut} onChange={(e) => setTokenOut(e.target.value)} required disabled={!tokenIn}>
            <option value="">— выберите токен —</option>
            {exchanges.map((ex) => (
              <option key={ex.token_to} value={ex.token_to}>
                {ex.token_to_name} (комиссия {ex.fee_percent}% + {ex.fee_fixed_usdc} USDC)
              </option>
            ))}
          </select>
        </label>

        <label>
          Сумма
          <input
            type="text"
            inputMode="decimal"
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            placeholder="0.0"
            required
          />
        </label>

        <label>
          Допустимое проскальзывание
          <select value={slippage} onChange={(e) => setSlippage(e.target.value)}>
            {SLIPPAGE_OPTIONS.map((s) => (
              <option key={s} value={s}>{s}%</option>
            ))}
          </select>
        </label>

        <label>
          Кошелёк приёма платежа
          <select value={walletType} onChange={(e) => setWalletType(e.target.value)}>
            <option value="eoa">EOA (обычный кошелёк)</option>
            <option value="safe">Safe (мультисиг-контракт)</option>
          </select>
        </label>

        <label>
          Ваш адрес кошелька (оплата и выплата)
          <div className="row">
            <input value={wallet} onChange={(e) => setWallet(e.target.value)} placeholder="0x..." required />
            {hasMetaMask() && (
              <button type="button" className="secondary" onClick={useMetaMaskAddress}>
                из MetaMask
              </button>
            )}
          </div>
        </label>

        {quote && (
          <div className="quote">
            {quote.available ? (
              <>
                <p>
                  Вы получите: <b>{quote.result_amount} {symbolOf(tokenOut)}</b>
                  {quote.amount_out_usdc && <span className="muted"> (≈ {quote.amount_out_usdc} USDC)</span>}
                </p>
                <p className="muted">
                  Комиссия: {quote.total_fee_amount} {symbolOf(tokenIn)}
                  {quote.total_fee_amount_usdc && ` (≈ ${quote.total_fee_amount_usdc} USDC)`}
                  {' · '}влияние на цену: {quote.price_impact}
                </p>
              </>
            ) : (
              <p className="error">Обмен по этой паре сейчас недоступен</p>
            )}
          </div>
        )}

        {error && <p className="error">{error}</p>}

        <button type="submit" disabled={busy || !quote || !quote.available}>
          Создать заказ
        </button>
      </form>
    </div>
  )
}
