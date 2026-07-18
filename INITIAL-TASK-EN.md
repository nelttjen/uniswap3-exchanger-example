# Crypto Swap Processing System — Assignment

**Русская версия → [README.ru.md](INITIAL-TASK-RU.md)**

**Level:** Middle → Middle+ · **Stack:** Go, gRPC, PostgreSQL, Web3

A study assignment: build a microservice back end that accepts a crypto payment,
runs it through independent checks, threshold-signs a swap, executes it on Uniswap
V3, and pays the result back to the user — over a real test network with real RPC.

The point is to practice production patterns end to end: mTLS / Zero Trust between
services, cryptographically-signed approvals, threshold signing, idempotent on-chain
broadcasting, and settlement through go-ethereum. Architecture and library choices
below the "must" line are yours to make — the requirements state *what*, not *how*.

---

## 1. Overview

A user exchanges one token for another — e.g. `ETH → USDC` on Ethereum Sepolia. The
system quotes the swap (fee already deducted), gives the user a company address to
pay, watches the chain for the incoming transfer, runs independent policy and risk
checks, threshold-signs the swap, executes it, and sends the output back to the user.

**Custodial, single-wallet model.** An order has exactly **one** user wallet: it both
pays in and receives the payout. There is no separate recipient address. This makes
the swap a two-step custodial action — the company receives token A, swaps it, and
sends token B back to the same wallet.

Default target network: **Ethereum Sepolia**. Design the schema and configuration so
additional networks can be added later (multi-network is a starred goal, §11).

---

## 2. What to build

Design the service boundaries yourself; the responsibilities below are mandatory. A
reasonable decomposition is one public HTTP service plus several internal gRPC
services, but the exact split is your decision to justify.

| Responsibility | Requirements |
|---|---|
| **Public API** | HTTP. Auth (JWT). Order creation, quote, order details. Never talks to signers or executes on-chain logic directly. |
| **Quoting** | Price a swap against the Uniswap V3 Quoter contract for a given pair/amount/network. Return the output amount and price impact. |
| **Payment detection** | Watch the chain and match an incoming transfer to a waiting order by the sender address (§3). Expire orders past their deadline. |
| **Orchestration** | Drive a paid order through checks → signing → execution → payout. Owns the order state machine. Holds no signing keys and makes no business decisions itself. |
| **Policy checks** | Business rules (§5). Signs its verdict. Internal only. |
| **Risk checks** | Behavioural + on-chain checks (§5). Signs its verdict. Internal only. |
| **Signing** | Stateless. Verify every approval, rebuild the transaction from typed parameters, sign it. Never broadcast. Threshold 2-of-3. |
| **Broadcasting** | The only component that sends transactions. Idempotent (§6). |

Internal services must not be reachable from outside the deployment network.

---

## 3. User flow and API

Endpoints below are the minimum; you may add more. All order routes require auth.

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/auth/register` | Register a user |
| `POST` | `/auth/login` | Obtain a JWT |
| `POST` | `/orders` | Create an order |
| `GET` | `/orders/:id` | Order + payment details |
| `GET` | `/tokens/.../quote` | Preview a quote before ordering |

**Create-order** accepts at least: the pair, the network, the input amount, the
user's wallet address, and a slippage tolerance. It returns the company **payment
address**, the **quote** (output the user will receive, fee already deducted), the
input amount to send, and a **payment deadline**.

**Requirements**

- The quote shown to the user must already have the gateway fee deducted (§7), and
  must include a stable-value (USD/USDC) representation of the amounts so the user
  understands the size in familiar terms.
- The user must see the fee before paying.
- A quote captured at creation time may drift by execution time. Persist enough to
  later verify the final quote is still within the user's slippage tolerance; reject
  or re-confirm otherwise.
- Enforce **one active order per user wallet** at a time.
- Identify an incoming payment by the **sender address** (the same user wallet
  captured on the order) together with the token and an amount that covers the order —
  not by a unique-amount suffix. The "one active order per wallet" rule is what makes
  this match unambiguous.

---

## 4. Order lifecycle

Model the order as an explicit state machine. At minimum, the following states and
the reason for each transition must be representable:

```
created → waiting_payment → payment_found → approval_pending
        → approvals_collected → swap_submitted → swap_confirmed
        → payout_submitted → paid
```

Terminal / branch states: `policy_rejected`, `risk_rejected`, `sign_rejected`,
`expired`, `quote_changed` (market moved before execution), `failed` / `errored`.

**Requirements**

- Persist the order state in the database; it — not any in-memory value or message —
  is the source of truth.
- Every transition must be idempotent: replaying the same trigger must not advance
  an order twice or double-execute an on-chain action.
- A crash or a lost signal at any point must be recoverable — a paid order must not
  get stuck because one process died. (A periodic reconcile over non-terminal orders
  is one acceptable approach.)

---

## 5. Checks

Policy and Risk run independently. **Every** active checker must approve before an
order can be signed. Each checker signs its own verdict (§6). Thresholds must be
configurable.

### Policy

| Check | Rejects when |
|---|---|
| Allowed network | Network is not in the allowed list |
| Blacklist | The payer wallet is blacklisted |
| Minimum size | Order value below the configured minimum (in USD) |
| Maximum size | Order value above the configured maximum |
| Liquidity | No Uniswap V3 route exists for the pair/amount |
| Slippage | Price impact exceeds the configured maximum (e.g. 5%) |

### Risk

| Check | Rejects when |
|---|---|
| Order velocity | Too many orders from one user in a short window |
| Daily volume | User's 24h volume exceeds the limit |
| Rejection rate | Too many recent rejected orders from the user |
| Address volume | One wallet's volume over a longer window exceeds the limit |
| Payment integrity | The recorded payment transaction does not verify on-chain (wrong token, amount, or reverted) |

The USD-sizing and liquidity checks must use a real on-chain quote, not a hard-coded
rate. The payment-integrity check must inspect the real transaction receipt.

---

## 6. Signing, execution, and security

### Zero Trust

- Every internal call is authenticated with **mTLS** against a project CA. No valid
  client certificate → no access, regardless of network position.
- The signing tier is the most protected: it must additionally restrict *which*
  identity may call it (not merely "has a valid cert"), and should be network-isolated
  so only the orchestrator can reach it.

### Signed approvals

- Define a **canonical, deterministic serialization** of the order payload that every
  service computes identically.
- Each checker signs that payload with its own private key (Ed25519 or ECDSA — your
  choice). The signer verifies **every** required approver's signature against the
  payload it re-derives itself. A missing, invalid, or non-approving signature must
  cause a `sign_rejected`.
- The orchestrator must be untrusted: compromising it must not let an attacker get a
  transaction signed, because it holds no keys and forges no approvals.

### Signer

- **Stateless.** It receives the payload plus all approvals in one call and keeps no
  intermediate state.
- It must **rebuild the transaction itself** from typed parameters and never sign
  opaque bytes handed to it.
- Verify the payload hasn't expired and hasn't already been signed (idempotency key).
- Threshold **2-of-3**: two independent signer nodes suffice; the third is redundancy.

### Broadcasting

- Exactly one component broadcasts. It must be **idempotent**: record the intent
  before sending, and use the on-chain nonce as the dedup lock so a crash between
  "sent" and "recorded" never double-sends.
- **Simulate before you spend gas.** Dry-run the signed transaction (e.g. `eth_call`)
  and catch reverts — in particular a moved market — before broadcasting. A swap that
  would revert on slippage should move the order to `quote_changed`, not burn gas.
- The swap must carry an on-chain **minimum-output guard** derived from the user's
  slippage tolerance.

### Settlement

- After the swap confirms, read the **actual** output from the receipt and pay it out
  to the user's wallet as a second, independently-idempotent transaction.

---

## 7. Gateway fee

The fee has a **percent** part and a **fixed** part (denominated in a stable token),
both configurable and independently zeroable.

- Snapshot both onto the order at creation — a later config change must not rewrite an
  in-flight order.
- Deduct the fee from the amount **before** swapping; the remainder is what goes to
  Uniswap, and the difference stays with the company.
- Convert the fixed stable-token fee into the input token using the same quote source.

> Example: 100 USDC order, 1% + 0.5 USDC fixed → swap 98.5 USDC, keep 1.5 USDC.

Persist the fee snapshot and the resulting swap amount so the order is auditable.

---

## 8. Data model

Design the schema (PostgreSQL). At minimum you need: users; supported tokens and
tradable pairs (with fee tier); orders (state, fee snapshot, in/out amounts and their
stable-value representation, quote/slippage fields, the user wallet, the company
payment address, payment tx hash, deadline); the signed approvals; a wallet
blacklist; and whatever is needed to make broadcasting idempotent (a write-ahead
record of outgoing transactions keyed so a retry can't double-send).

Use migrations and a typed query layer. Enforce the invariants from §3–§6 with
database constraints where you can (e.g. one active order per wallet; one payment tx
settles one order).

---

## 9. Behavioural requirements (acceptance criteria)

The system must reach the stated state for each condition. These are the correctness
bar; automating them as tests is a starred goal (§11).

| Condition | Expected state |
|---|---|
| Payment not received before the deadline | `expired` |
| Payment received after the deadline | `expired` |
| Disallowed network | `policy_rejected` |
| Amount below minimum / above maximum | `policy_rejected` |
| No Uniswap liquidity for the pair | `policy_rejected` |
| Slippage above the limit | `policy_rejected` |
| Swap amount after fee below the minimum | `policy_rejected` |
| Payer wallet blacklisted | `risk_rejected` |
| Too many orders in the window | `risk_rejected` |
| Daily volume exceeded | `risk_rejected` |
| Payment tx fails on-chain verification | `risk_rejected` |
| Any payload field tampered after approvals | `sign_rejected` |
| Same order submitted to the signer twice | `sign_rejected` (idempotency) |
| An approval missing or with an invalid signature | `sign_rejected` |

---

## 10. gRPC contracts

Design the `.proto` files yourself. At minimum, the internal contract must let the
orchestrator: request a quote, run each checker's `Check`, obtain a `Sign` from a
signer node, and hand a signed transaction to the broadcaster. Approvals travel with
the payload as one package to the (stateless) signer.

---

## 11. Starred goals (★)

Optional, in rough order of value. Attempt after the core is solid.

- **★ Gnosis Safe multisig.** Support a Safe smart-account wallet as an alternative to
  a plain key: threshold owner signatures (EIP-712), assembled into an on-chain
  `execTransaction`. This is where the stateless-signer / idempotent-broadcaster split
  pays off.
- **★ Kafka messaging.** Replace direct calls / polling with event-driven wake-ups
  between services where it fits (order created, order ready, chain transactions).
  Delivery is at-least-once — your state transitions must already tolerate that.
- **★ Automated tests.** Cover the behavioural requirements of §9 as unit / integration
  tests.
- **★ Multi-network.** Make the network a first-class axis (per-network RPC, quote
  source, wallets, tokens). Ship with Ethereum Sepolia by default and add a second.
- **★ Audit log.** A dedicated, append-only journal of every status transition and
  error, separate from the mutable order row.
- **★ Mainnet dry-run.** Verify the pipeline behaves against a mainnet fork or the real
  network (read-only / simulated where prudent).

---

## 12. Environment checklist

Set these up yourself (no step-by-step provided):

- An RPC provider (e.g. Alchemy) with an HTTPS endpoint for your target network.
- A company wallet and a swap-execution wallet, funded with test ETH (gas) and test
  tokens. Keys live in the environment, never in code.
- Uniswap V3 contract addresses (Router, Quoter) and the token addresses for your
  network; confirm a pool exists for your pair.
- A project CA and a per-service certificate for mTLS; secrets and cert paths come
  from the environment, behaviour from config files.
- PostgreSQL, migrations applied, query code generated.

---

## 13. What is evaluated

- **Correctness** against §9 — the negative paths matter as much as the happy path.
- **Security model** — is Zero Trust real? Does compromising the orchestrator get an
  attacker anything?
- **Idempotency & recovery** — kill a process mid-flight; does the order still settle
  exactly once?
- **Code quality** — clear service boundaries, typed contracts, migrations, config vs
  secrets separation.
- **Judgement** — sensible decisions where the spec left *how* open, and the honesty
  to leave a hard thing un-built rather than half-built.
