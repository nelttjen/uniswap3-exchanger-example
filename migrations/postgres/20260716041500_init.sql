-- +goose Up
-- +goose StatementBegin
create type user_role as enum('admin', 'member');

create table users (
    id uuid primary key not null default gen_random_uuid(),
    username varchar(255) not null unique,
    password varchar(255) not null,
    email varchar(255) not null unique,
    role user_role not null default 'member',
    blocked boolean not null default false,

    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create type networks as enum(
    'eth-sepolia',
    'base-sepolia'
);

create table tokens (
    id serial primary key,
    network networks not null,
    address varchar(255) not null,
    symbol varchar(20) not null,
    decimals integer not null,
    name varchar(255) not null,
    unique(network, address)
);

create table exchange_directions (
    id serial primary key,
    from_token integer references tokens(id) not null,
    to_token integer references tokens(id) not null,
    fee_tier integer not null default 3000,
    is_active boolean not null default true,
    commission_percent numeric (5, 2) not null default 0.0,
    commission_fixed_usdc numeric (10, 6) not null default 0.0,
    unique(from_token, to_token, fee_tier)
);

--   created -> waiting_payment -> payment_found -> approval_pending -> approvals_collected
--   -> swap_submitted -> swap_confirmed -> payout_submitted -> paid
create type order_status as enum(
    'created',
    'waiting_payment',
    'payment_found',
    'approval_pending',
    'policy_rejected',
    'risk_rejected',
    'approvals_collected',
    'swap_submitted',
    'swap_confirmed',
    'payout_submitted',
    'paid',

    'quote_changed',
    'refunding',

    'refund',
    'expired',
    'failed',
    'sign_rejected',
    'errored'
);

create type wallet_type as enum('eoa', 'safe');

create table orders (
    id uuid primary key not null default gen_random_uuid(),
    user_id uuid references users(id) not null,
    status order_status not null,
    exchange_direction_id integer references exchange_directions(id) not null,
    commission_percent_snapshot numeric (5, 2) not null default 0.0,
    commission_fixed_usdc_snapshot numeric (10, 6) not null default 0.0,

    commission_amount_percent numeric (36, 18) not null default 0.0,
    commission_amount_fixed numeric (36, 18) not null default 0.0,

    amount_in numeric (36, 18) not null default 0.0,
    amount_out numeric (36, 18) not null default 0.0,
    amount_in_usdc numeric (24, 6) not null default 0.0,
    amount_out_usdc numeric (24, 6) not null default 0.0,

    slippage_tolerance numeric(4, 2) not null default 0,
    initial_quote_amount numeric(36, 18) not null default 0,
    quote_amount numeric(36, 18) not null default 0,
    executed_quote_amount numeric(36, 18) not null default 0,
    quote_change_confirmed_at timestamptz,

    client_address varchar(1024) not null default '',        -- user wallet: pays in and receives payout/refund
    payment_address varchar(1024) not null default '',        -- company wallet
    payment_wallet_type wallet_type not null default 'eoa',
    payment_tx_hash varchar(255) not null default '',
    payment_amount numeric(36, 18) not null default 0,

    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create unique index uniq_active_order_per_wallet
    on orders (lower(client_address))
    where status not in ('policy_rejected', 'risk_rejected', 'expired', 'failed', 'refund', 'paid', 'errored')
      and client_address != '';

create unique index uniq_orders_payment_tx_hash
    on orders (payment_tx_hash)
    where payment_tx_hash != '';

create table policy_approvals (
    id serial primary key,
    order_id uuid references orders(id) not null,
    is_approved boolean not null default false,
    payload_hash varchar(1024) not null,
    signature varchar(1024) not null,
    created_at timestamptz not null default now()
);

create table risk_approvals (
    id serial primary key,
    order_id uuid references orders(id) not null,
    is_approved boolean not null default false,
    payload_hash varchar(1024) not null,
    signature varchar(1024) not null,
    created_at timestamptz not null default now()
);

create table wallets_blacklist (
    id serial primary key,
    address varchar(255) not null,
    network networks, -- null is: all networks
    reason varchar(255) default '',
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    unique (address, network)
);

create type submission_kind as enum('swap', 'payout', 'refund');

create type submission_status as enum('submitting', 'submitted', 'confirmed', 'failed');

-- wal for blockchain transactions
create table submissions (
    id uuid primary key not null default gen_random_uuid(),
    idempotency_key varchar(255) not null unique,
    order_id uuid references orders(id) not null,
    kind submission_kind not null,
    network networks not null,
    wallet_type wallet_type not null default 'eoa',
    from_address varchar(255) not null,
    nonce bigint not null,
    tx_hash varchar(255) not null default '',
    status submission_status not null default 'submitting',

    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create index submissions_order_id_idx on submissions(order_id);

create unique index uniq_submissions_tx_hash
    on submissions (tx_hash)
    where tx_hash != '';

create unique index uniq_submissions_wallet_nonce
    on submissions (network, lower(from_address), nonce)
    where status != 'failed';

create table scanner_cursors (
    network networks primary key,
    last_scanned_block bigint not null,
    updated_at timestamptz not null default now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
drop table scanner_cursors;
drop table submissions;
drop table wallets_blacklist;
drop table risk_approvals;
drop table policy_approvals;
drop table orders;
drop table exchange_directions;
drop table tokens;
drop table users;
drop type submission_status;
drop type submission_kind;
drop type wallet_type;
drop type order_status;
drop type networks;
drop type user_role;
-- +goose StatementEnd
