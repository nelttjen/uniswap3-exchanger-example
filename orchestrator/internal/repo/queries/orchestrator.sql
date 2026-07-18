-- name: GetOrderForProcessing :one
select o.id, o.user_id, o.status,
       o.client_address, o.payment_address, o.payment_tx_hash, o.payment_wallet_type,
       o.amount_in, o.quote_amount, o.payment_amount,
       o.executed_quote_amount,
       o.commission_amount_percent, o.commission_amount_fixed,
       o.slippage_tolerance,
       ed.fee_tier,
       t0.network,
       t0.address as token_in_address, t0.decimals as token_in_decimals,
       t1.address as token_out_address, t1.decimals as token_out_decimals
from orders o
join exchange_directions ed on ed.id = o.exchange_direction_id
join tokens t0 on t0.id = ed.from_token
join tokens t1 on t1.id = ed.to_token
where o.id = sqlc.arg(order_id);

-- name: MarkApprovalPending :execrows
update orders set status = 'approval_pending', updated_at = now()
where id = sqlc.arg(order_id) and status = 'payment_found';

-- name: MarkApprovalsCollected :execrows
update orders set status = 'approvals_collected', updated_at = now()
where id = sqlc.arg(order_id) and status = 'approval_pending';

-- name: MarkRejected :execrows
-- reject verdict maps to a checker-specific final status (policy_rejected/risk_rejected)
update orders set status = sqlc.arg(status), updated_at = now()
where id = sqlc.arg(order_id) and status = 'approval_pending';

-- name: MarkSwapSubmitted :execrows
update orders set status = 'swap_submitted', updated_at = now()
where id = sqlc.arg(order_id) and status = 'approvals_collected';

-- name: MarkSwapConfirmed :execrows
update orders set status = 'swap_confirmed', updated_at = now()
where id = sqlc.arg(order_id) and status = 'swap_submitted';

-- name: SetExecutedAmounts :exec
-- executed_actual = raw on-chain swap output; executed = min(actual, quote) = what the user gets
update orders
set executed_actual_quote_amount = sqlc.arg(executed_actual),
    executed_quote_amount = sqlc.arg(executed),
    updated_at = now()
where id = sqlc.arg(order_id);

-- name: MarkQuoteChanged :execrows
-- swap simulation failed: the market moved below the quote we owe, the user
-- must re-confirm (or decline into refunding)
update orders set status = 'quote_changed', updated_at = now()
where id = sqlc.arg(order_id) and status = 'approvals_collected';

-- name: MarkPayoutSubmitted :execrows
update orders set status = 'payout_submitted', updated_at = now()
where id = sqlc.arg(order_id) and status = 'swap_confirmed';

-- name: MarkPaid :execrows
update orders set status = 'paid', updated_at = now()
where id = sqlc.arg(order_id) and status = 'payout_submitted';

-- name: MarkErrored :execrows
-- something broke mid-flight, admin resolves manually
update orders set status = 'errored', updated_at = now()
where id = sqlc.arg(order_id)
  and status in ('approval_pending', 'approvals_collected', 'swap_submitted', 'swap_confirmed', 'payout_submitted');

-- name: ListOrdersInStatus :many
-- reconcile source: stuck orders re-enter the pipeline from their current state
select id from orders
where status = sqlc.arg(status)
order by updated_at
limit 100;

-- name: RefundStuckQuoteChanged :execrows
-- quote_changed is the only state where we wait for the user while already
-- holding their money: after the timeout the order goes to manual refund
update orders set status = 'refunding', updated_at = now()
where status = 'quote_changed'
  and updated_at < now() - (sqlc.arg(older_than)::interval);

-- name: InsertPolicyApproval :exec
insert into policy_approvals(order_id, is_approved, payload_hash, signature)
values (sqlc.arg(order_id), sqlc.arg(is_approved), sqlc.arg(payload_hash), sqlc.arg(signature));

-- name: InsertRiskApproval :exec
insert into risk_approvals(order_id, is_approved, payload_hash, signature)
values (sqlc.arg(order_id), sqlc.arg(is_approved), sqlc.arg(payload_hash), sqlc.arg(signature));

-- name: GetLatestPolicyApproval :one
select * from policy_approvals
where order_id = sqlc.arg(order_id)
order by created_at desc limit 1;

-- name: GetLatestRiskApproval :one
select * from risk_approvals
where order_id = sqlc.arg(order_id)
order by created_at desc limit 1;

-- name: GetLatestSubmission :one
select * from submissions
where order_id = sqlc.arg(order_id) and kind = sqlc.arg(kind)
order by created_at desc limit 1;
