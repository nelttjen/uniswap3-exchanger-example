-- name: GetOrderForCheck :one
select o.id, o.user_id, o.client_address, o.status, o.amount_in_usdc, o.created_at,
       o.amount_in, o.quote_amount, o.payment_amount,
       o.payment_address, o.payment_tx_hash,
       t0.network,
       t0.address as token_in_address, t0.decimals as token_in_decimals,
       t1.address as token_out_address
from orders o
join exchange_directions ed on ed.id = o.exchange_direction_id
join tokens t0 on t0.id = ed.from_token
join tokens t1 on t1.id = ed.to_token
where o.id = sqlc.arg(order_id);

-- name: CountRecentOrdersByUser :one
-- the checked order itself is excluded: the rule is about OTHER recent orders
select count(*) from orders
where user_id = sqlc.arg(user_id)
  and id != sqlc.arg(order_id)
  and created_at > now() - interval '10 minutes';

-- name: SumDayVolumeUSDCByUser :one
select coalesce(sum(amount_in_usdc), 0)::numeric as volume from orders
where user_id = sqlc.arg(user_id)
  and id != sqlc.arg(order_id)
  and created_at > now() - interval '24 hours';

-- name: CountRejectedByUserToday :one
select count(*) from orders
where user_id = sqlc.arg(user_id)
  and status in ('policy_rejected', 'risk_rejected', 'sign_rejected')
  and updated_at > now() - interval '24 hours';

-- name: SumMonthVolumeUSDCByAddress :one
select coalesce(sum(amount_in_usdc), 0)::numeric as volume from orders
where lower(client_address) = lower(sqlc.arg(client_address))
  and id != sqlc.arg(order_id)
  and created_at > now() - interval '30 days';
