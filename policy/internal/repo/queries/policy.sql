-- name: GetOrderForCheck :one
select o.id, o.user_id, o.client_address, o.status,
       o.amount_in, o.amount_in_usdc, o.slippage_tolerance,
       o.quote_amount, o.payment_amount,
       o.payment_address, o.payment_tx_hash,
       ed.fee_tier,
       t0.network,
       t0.address as token_in_address, t0.decimals as token_in_decimals,
       t1.address as token_out_address, t1.decimals as token_out_decimals
from orders o
join exchange_directions ed on ed.id = o.exchange_direction_id
join tokens t0 on t0.id = ed.from_token
join tokens t1 on t1.id = ed.to_token
where o.id = sqlc.arg(order_id);

-- name: IsWalletBlacklisted :one
select exists(
    select 1
    from wallets_blacklist
    where lower(address) = lower(sqlc.arg(address))
      and (network = sqlc.arg(network) or network is null) -- null network = blacklisted on all networks
);

-- name: GetUsdcPairInfo :one
-- USDC/token pool registered for quoting: first address is always USDC
select ed.fee_tier, t0.decimals as usdc_decimals
from exchange_directions ed
join tokens t0 on t0.id = ed.from_token
join tokens t1 on t1.id = ed.to_token
where t0.address = sqlc.arg(usdc_address)
  and t1.address = sqlc.arg(token_address)
  and t0.network = sqlc.arg(network);
