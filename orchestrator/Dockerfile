FROM golang:1.25-bookworm AS orchestrator-build

WORKDIR /src

COPY ./go.mod ./go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/run ./cmd

FROM debian:bookworm-slim AS runtime

RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=orchestrator-build /out/run /app
COPY --from=orchestrator-build /src/config /app/config

ENTRYPOINT ["/app/run"]
