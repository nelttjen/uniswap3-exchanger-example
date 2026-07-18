-- +goose Up
-- +goose StatementBegin
alter table orders add column deadline_at timestamptz;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
alter table orders drop column deadline_at;
-- +goose StatementEnd
