package services

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type BaseParams struct {
	Logger *zap.Logger
	DB     *pgxpool.Pool
}

// i was using uber fx with fx.In, but then i removed and it stays as a base
