-- for tokens and exchange dir, i don't want to create 2 separate because tokens has 1-2 queries i guess

-- name: GetTokenInfo :one
select * from tokens
where address = $1 and network = $2;

-- name: ListAvailableTokens :many
select *
from tokens
where sqlc.narg('network')::networks is null or network = sqlc.narg('network')::networks;

-- name: GetExchangeInfoByAddresses :one
select ed.id as exchange_direction_id, ed.fee_tier, ed.commission_fixed_usdc, ed.commission_percent,
       t0.address as token0address, t0.symbol as token0symbol, t0.decimals as token0decimals, t0.name as token0name,
       t1.address as token1address, t1.symbol as token1symbol, t1.decimals as token1decimals, t1.name as token1name
from exchange_directions ed
join tokens t0 on t0.id = ed.from_token
join tokens t1 on t1.id = ed.to_token
where t0.address = $1 and t1.address = $2
  and (t0.network = t1.network and t0.network = $3); --only allow same network

-- name: ListAvailableExchanges :many
select ed.id as exchange_direction_id, ed.fee_tier, ed.commission_fixed_usdc, ed.commission_percent,
    t0.address as token0address, t0.symbol as token0symbol, t0.decimals as token0decimals, t0.name as token0name,
    t1.address as token1address, t1.symbol as token1symbol, t1.decimals as token1decimals, t1.name as token1name
from exchange_directions ed
join tokens t0 on t0.id = from_token
join tokens t1 on t1.id = to_token
where t0.address = $1 and t0.network = $2 and ed.is_active = true;

-- name: GetExchangeInfoByID :one
select ed.id as exchange_direction_id, ed.fee_tier, ed.commission_fixed_usdc, ed.commission_percent,
       t0.address as token0address, t0.symbol as token0symbol, t0.decimals as token0decimals, t0.name as token0name,
       t1.address as token1address, t1.symbol as token1symbol, t1.decimals as token1decimals, t1.name as token1name
from exchange_directions ed
join tokens t0 on t0.id = ed.from_token
join tokens t1 on t1.id = ed.to_token
where ed.id = $1;