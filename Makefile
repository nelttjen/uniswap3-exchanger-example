
LOCALDB="postgres://admin_local:admin_local@localhost:5432/crypto-exchange?sslmode=disable"

goose-create:
	@read -p "Enter migration name: " name; \
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD)/migrations/postgres:/migrations -e GOOSE_COMMAND="create" \
	 -e GOOSE_COMMAND_ARG="$$name sql" \
	 kukymbr/goose-docker:3.24.3

goose-migrate:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD)/migrations/postgres:/migrations --network host \
	-e GOOSE_DRIVER=postgres -e GOOSE_DBSTRING=$(LOCALDB) -e GOOSE_COMMAND="up" \
	kukymbr/goose-docker:3.24.3 -dir /migrations

goose-status:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD)/migrations/postgres:/migrations --network host \
	-e GOOSE_DRIVER=postgres -e GOOSE_DBSTRING=$(LOCALDB) -e GOOSE_COMMAND="status" \
	kukymbr/goose-docker:3.24.3 -dir /migrations

goose-down:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD)/migrations/postgres:/migrations --network host \
	-e GOOSE_DRIVER=postgres -e GOOSE_DBSTRING=$(LOCALDB) -e GOOSE_COMMAND="down" \
	kukymbr/goose-docker:3.24.3 -dir /migrations

goose-reset:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD)/migrations/postgres:/migrations --network host \
	-e GOOSE_DRIVER=postgres -e GOOSE_DBSTRING=$(LOCALDB) -e GOOSE_COMMAND="reset" \
	kukymbr/goose-docker:3.24.3 -dir /migrations

api-sql:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD):/src -w /src sqlc/sqlc:1.30.0 generate -f api/internal/repo/sqlc.yaml

payments-sql:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD):/src -w /src sqlc/sqlc:1.30.0 generate -f payments/internal/repo/sqlc.yaml

risk-sql:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD):/src -w /src sqlc/sqlc:1.30.0 generate -f risk/internal/repo/sqlc.yaml

policy-sql:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD):/src -w /src sqlc/sqlc:1.30.0 generate -f policy/internal/repo/sqlc.yaml

submitter-sql:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD):/src -w /src sqlc/sqlc:1.30.0 generate -f submitter/internal/repo/sqlc.yaml

orchestrator-sql:
	docker run --rm \
	--user $(shell id -u):$(shell id -g) \
	-v $(PWD):/src -w /src sqlc/sqlc:1.30.0 generate -f orchestrator/internal/repo/sqlc.yaml

sql-all: api-sql payments-sql risk-sql policy-sql submitter-sql orchestrator-sql

abigen:
	abigen \
		--abi=quoter/internal/services/chains/eth/quoter.abi.json \
		--pkg=eth \
		--type=UniswapV3QuoterV2 \
		--out=quoter/internal/services/chains/eth/quoter_abi.go

proto-quoter:
	protoc \
		--proto_path=proto \
		--go_out=quoter/internal/proto/quoter --go_opt=paths=source_relative \
		--go-grpc_out=quoter/internal/proto/quoter --go-grpc_opt=paths=source_relative \
		proto/quoter.proto

proto-quoter-api:
	protoc \
		--proto_path=proto \
		--go_out=api/internal/proto/quoter --go_opt=paths=source_relative \
		--go-grpc_out=api/internal/proto/quoter --go-grpc_opt=paths=source_relative,require_unimplemented_servers=false \
		proto/quoter.proto

proto-quoter-policy:
	protoc \
		--proto_path=proto \
		--go_out=policy/internal/proto/quoter --go_opt=paths=source_relative \
		--go-grpc_out=policy/internal/proto/quoter --go-grpc_opt=paths=source_relative,require_unimplemented_servers=false \
		proto/quoter.proto

proto-checker-risk:
	protoc \
		--proto_path=proto \
		--go_out=risk/internal/proto/checker --go_opt=paths=source_relative \
		--go-grpc_out=risk/internal/proto/checker --go-grpc_opt=paths=source_relative \
		proto/checker.proto

proto-signer:
	protoc \
		--proto_path=proto \
		--go_out=signer/internal/proto/signer --go_opt=paths=source_relative \
		--go-grpc_out=signer/internal/proto/signer --go-grpc_opt=paths=source_relative \
		proto/signer.proto

proto-orchestrator:
	protoc \
		--proto_path=proto \
		--go_out=orchestrator/internal/proto/checker --go_opt=paths=source_relative \
		--go-grpc_out=orchestrator/internal/proto/checker --go-grpc_opt=paths=source_relative,require_unimplemented_servers=false \
		proto/checker.proto
	protoc \
		--proto_path=proto \
		--go_out=orchestrator/internal/proto/signer --go_opt=paths=source_relative \
		--go-grpc_out=orchestrator/internal/proto/signer --go-grpc_opt=paths=source_relative,require_unimplemented_servers=false \
		proto/signer.proto
	protoc \
		--proto_path=proto \
		--go_out=orchestrator/internal/proto/submitter --go_opt=paths=source_relative \
		--go-grpc_out=orchestrator/internal/proto/submitter --go-grpc_opt=paths=source_relative,require_unimplemented_servers=false \
		proto/submitter.proto

proto-submitter:
	protoc \
		--proto_path=proto \
		--go_out=submitter/internal/proto/submitter --go_opt=paths=source_relative \
		--go-grpc_out=submitter/internal/proto/submitter --go-grpc_opt=paths=source_relative \
		proto/submitter.proto

proto-checker-policy:
	protoc \
		--proto_path=proto \
		--go_out=policy/internal/proto/checker --go_opt=paths=source_relative \
		--go-grpc_out=policy/internal/proto/checker --go-grpc_opt=paths=source_relative \
		proto/checker.proto