# Crypto Exchanger — learning web client

A minimal React (Vite) frontend for the exchanger API: register/login, pick a pair,
get a quote, create an order, pay via MetaMask, and poll the order status once a second.

## Run (dev)

Requires the API running on `localhost:8000` (port from `api/config/local.yaml`).
The API has no CORS middleware, so all requests go through the Vite dev proxy
(`/api/*` → `localhost:8000`).

```bash
# node was installed locally into ~/.local/opt (none was present system-wide)
export PATH=~/.local/opt/node-v22.17.0-linux-x64/bin:$PATH

cd web
npm install
npm run dev   # http://localhost:5173
```

## Run (docker)

Standalone container: nginx serves the built static files and proxies `/api/*`
to the API running on the host at `localhost:8000`.

```bash
cd build/local
docker compose -f docker-compose-frontend.yaml up -d --build
# http://localhost:5173
```

## How it works

- `src/api.js` — fetch wrapper: JWT in localStorage, auto-refresh on 401.
- `src/eth.js` — MetaMask payments without ethers.js: native ETH (`value`)
  or ERC-20 `transfer(address,uint256)`; token decimals are read via `eth_call`.
- `src/NewOrder.jsx` — network → token → direction → amount → quote (400ms debounce) →
  slippage (0.5 / 1 / 2 / 5%) → create order.
- `src/OrderStatus.jsx` — polls `GET /orders/:id/payment` once a second until a terminal
  status; "Pay with MetaMask" button and accept/decline for a changed quote.
