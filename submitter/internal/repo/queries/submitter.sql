-- name: InsertSubmission :one
-- write-ahead intent: inserted BEFORE broadcast; ErrNoRows = idempotency_key taken
insert into submissions(idempotency_key, order_id, kind, network, wallet_type, from_address, nonce, tx_hash, status)
values (sqlc.arg(idempotency_key), sqlc.arg(order_id), sqlc.arg(kind), sqlc.arg(network),
        sqlc.arg(wallet_type), sqlc.arg(from_address), sqlc.arg(nonce), sqlc.arg(tx_hash), 'submitting')
on conflict (idempotency_key) do nothing
returning id;

-- name: GetSubmissionByIdempotencyKey :one
select * from submissions
where idempotency_key = sqlc.arg(idempotency_key);

-- name: SetSubmissionStatus :exec
update submissions
set status = sqlc.arg(status), updated_at = now()
where id = sqlc.arg(id);

-- name: SupersedeSubmission :execrows
-- a prior attempt recorded intent but its broadcast was never acknowledged
-- (still 'submitting'); a retry re-priced the tx to a new hash/nonce. Replace
-- the never-broadcast tx so the same idempotency key can be reused.
update submissions
set tx_hash = sqlc.arg(tx_hash), nonce = sqlc.arg(nonce), status = 'submitting', updated_at = now()
where idempotency_key = sqlc.arg(idempotency_key)
  and status = 'submitting';

-- name: ListUnfinishedSubmissions :many
select * from submissions
where status in ('submitting', 'submitted');

-- name: MaxLiveNonce :one
-- highest nonce held by a live (non-failed) submission of the wallet:
-- Prepare must never hand out a nonce below or equal to it
select coalesce(max(nonce), -1)::bigint as max_nonce from submissions
where network = sqlc.arg(network)
  and lower(from_address) = lower(sqlc.arg(from_address))
  and status != 'failed';
