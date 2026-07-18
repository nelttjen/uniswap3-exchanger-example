-- +goose Up
-- +goose StatementBegin
alter table orders add column executed_actual_quote_amount numeric(36, 18) not null default 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
alter table orders drop column executed_actual_quote_amount;
-- +goose StatementEnd
