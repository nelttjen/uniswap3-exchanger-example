-- name: AssignPaymentAddress :execrows
update orders
set payment_address = sqlc.arg(payment_address),
    status = 'waiting_payment',
    updated_at = now()
where id = sqlc.arg(order_id)
  and payment_address = ''
  and status = 'created';

-- name: ExpireOverdueOrders :execrows
-- past the deadline and still unpaid: the payment window is closed
update orders
set status = 'expired', updated_at = now()
where status = 'waiting_payment'
  and deadline_at is not null
  and deadline_at < now();

-- name: ListScanAddresses :many
select distinct o.payment_address
from orders o
join exchange_directions ed on ed.id = o.exchange_direction_id
join tokens t0 on t0.id = ed.from_token
where t0.network = sqlc.arg(network)
  and o.payment_address != ''
  and o.status not in ('policy_rejected', 'risk_rejected', 'expired', 'failed', 'refund', 'paid', 'errored');

-- name: GetWaitingOrderByPayer :one
select o.id, o.amount_in, o.payment_address,
       t0.address as token_in_address, t0.decimals as token_in_decimals
from orders o
join exchange_directions ed on ed.id = o.exchange_direction_id
join tokens t0 on t0.id = ed.from_token
where lower(o.client_address) = lower(sqlc.arg(client_address))
  and t0.network = sqlc.arg(network)
  and o.status = 'waiting_payment';

-- name: MarkOrderPaymentFound :execrows
update orders
set status = 'payment_found',
    payment_tx_hash = sqlc.arg(tx_hash),
    payment_amount = sqlc.arg(payment_amount), -- actually received, refunds return exactly this
    updated_at = now()
where id = sqlc.arg(order_id)
  and status = 'waiting_payment'
  and payment_tx_hash = '';

-- name: GetScannerCursor :one
select last_scanned_block from scanner_cursors
where network = sqlc.arg(network);

-- name: SetScannerCursor :exec
insert into scanner_cursors(network, last_scanned_block)
values (sqlc.arg(network), sqlc.arg(last_scanned_block))
on conflict (network) do
update set last_scanned_block = excluded.last_scanned_block, updated_at = now();
