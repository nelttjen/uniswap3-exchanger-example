-- +goose Up
-- +goose StatementBegin
insert into tokens(id, network, address, symbol, decimals, name)
values
    (1, 'eth-sepolia', '0x0000000000000000000000000000000000000000', 'ETH', 18, 'Ethereum'),
    (2, 'eth-sepolia', '0x95dff03a82f78cd38dba6a2e2e64437a923b4056', 'FUSDC', 6, 'Fake USDC'),
    (3, 'eth-sepolia', '0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238', 'USDC', 6, 'USD Coin');

insert into exchange_directions(id, from_token, to_token, fee_tier, is_active, commission_percent, commission_fixed_usdc)
values
    (1, 1, 2, 3000, true, 1.0, 5.0),
    (2, 2, 1, 3000, true, 1.0, 5.0),
    (3, 1, 3, 3000, false, 0.0, 0.0), -- quota use only
    (4, 3, 1, 3000, false, 0.0, 0.0), -- quota use only
    (5, 2, 3, 500, false, 0.0, 0.0),  -- quota use only
    (6, 3, 2, 500, false, 0.0, 0.0);  -- quota use only

select setval('tokens_id_seq', (select max(id) from tokens));
select setval('exchange_directions_id_seq', (select max(id) from exchange_directions));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
delete from exchange_directions where id in (1, 2, 3, 4, 5, 6);
delete from tokens where id in (1, 2, 3);
-- +goose StatementEnd
