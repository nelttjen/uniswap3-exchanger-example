-- name: Temp :one
select 1;

-- name: IsWalletBlacklisted :one
select exists(
    select 1
    from wallets_blacklist
    where lower(address) = lower(sqlc.arg(address))
      and (network = sqlc.arg(network) or network is null) -- null network = blacklisted on all networks
);

-- name: InitOrder :one
insert into orders(user_id, status, exchange_direction_id,
                   commission_percent_snapshot, commission_fixed_usdc_snapshot, commission_amount_percent, commission_amount_fixed,
                   amount_in, amount_out, amount_in_usdc, amount_out_usdc,
                   slippage_tolerance, initial_quote_amount, quote_amount, client_address,
                   deadline_at, payment_wallet_type)
values ($1, $2, $3,
        $4, $5, $6, $7,
        $8, $9, $10, $11,
        $12, $13, $14, $15,
        $16, $17)
returning id;

-- name: ConfirmChangedQuote :one
-- CAS: user accepted the new quote -> approvals must be re-collected over the
-- new payload (its hash changed), so the order goes back to approval_pending;
-- returns the order network for the order.ready event
update orders
set status = 'approval_pending',
    quote_amount = sqlc.arg(quote_amount),
    quote_change_confirmed_at = now(),
    updated_at = now()
where orders.id = sqlc.arg(order_id)
  and orders.user_id = sqlc.arg(user_id)
  and orders.status = 'quote_changed'
returning (
    select t0.network
    from exchange_directions ed
    join tokens t0 on t0.id = ed.from_token
    where ed.id = orders.exchange_direction_id
)::networks as network;

-- name: DeclineChangedQuote :execrows
-- CAS: user declined the new quote, money goes back; refunds are processed
-- manually by an admin, no automation on purpose
update orders
set status = 'refunding',
    updated_at = now()
where id = sqlc.arg(order_id)
  and user_id = sqlc.arg(user_id)
  and status = 'quote_changed';

-- name: GetOrderPaymentInfo :one
select o.id, o.status,
       o.commission_percent_snapshot, o.commission_fixed_usdc_snapshot,
       o.commission_amount_percent, o.commission_amount_fixed,
       o.amount_in, o.amount_out, o.amount_in_usdc, o.amount_out_usdc,
       o.slippage_tolerance, o.initial_quote_amount, o.quote_amount,
       o.client_address, o.payment_address, o.created_at,
       t0.network,
       t0.address as token_in_address, t0.symbol as token_in_symbol,
       t1.address as token_out_address, t1.symbol as token_out_symbol
from orders o
join exchange_directions ed on ed.id = o.exchange_direction_id
join tokens t0 on t0.id = ed.from_token
join tokens t1 on t1.id = ed.to_token
where o.id = $1 and o.user_id = $2;
