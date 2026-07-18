// Минимальная работа с MetaMask без ethers.js: хватает для оплаты заказа
export const ZERO_ADDRESS = '0x0000000000000000000000000000000000000000'

const CHAIN_IDS = {
  'eth-sepolia': '0xaa36a7', // 11155111
  'base-sepolia': '0x14a34', // 84532
}

export function hasMetaMask() {
  return typeof window.ethereum !== 'undefined'
}

export async function connectWallet() {
  const [account] = await window.ethereum.request({ method: 'eth_requestAccounts' })
  return account
}

async function ensureChain(network) {
  const chainId = CHAIN_IDS[network]
  if (!chainId) throw new Error(`Неизвестная сеть: ${network}`)
  const current = await window.ethereum.request({ method: 'eth_chainId' })
  if (current !== chainId) {
    await window.ethereum.request({
      method: 'wallet_switchEthereumChain',
      params: [{ chainId }],
    })
  }
}

// человекочитаемая сумма ("0.15") -> raw-единицы токена (BigInt)
export function toRawUnits(amount, decimals) {
  const [int, frac = ''] = String(amount).trim().split('.')
  if (frac.length > decimals) throw new Error('Слишком много знаков после запятой')
  return BigInt(int || '0') * 10n ** BigInt(decimals) + BigInt(frac.padEnd(decimals, '0') || '0')
}

async function getTokenDecimals(tokenAddress) {
  // eth_call decimals() = 0x313ce567
  const result = await window.ethereum.request({
    method: 'eth_call',
    params: [{ to: tokenAddress, data: '0x313ce567' }, 'latest'],
  })
  return Number(BigInt(result))
}

// оплата заказа: нативный ETH или ERC-20 transfer на payment_address
export async function payOrder({ network, tokenAddress, to, amount }) {
  const from = await connectWallet()
  await ensureChain(network)

  let tx
  if (tokenAddress.toLowerCase() === ZERO_ADDRESS) {
    const value = toRawUnits(amount, 18)
    tx = { from, to, value: '0x' + value.toString(16) }
  } else {
    const decimals = await getTokenDecimals(tokenAddress)
    const raw = toRawUnits(amount, decimals)
    // transfer(address,uint256) = 0xa9059cbb
    const data =
      '0xa9059cbb' +
      to.toLowerCase().replace('0x', '').padStart(64, '0') +
      raw.toString(16).padStart(64, '0')
    tx = { from, to: tokenAddress, data }
  }

  return window.ethereum.request({ method: 'eth_sendTransaction', params: [tx] })
}
