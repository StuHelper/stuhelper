package system

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	DB      *pgxpool.Pool
	Enabled []string
}

type Capabilities struct {
	Version string   `json:"version"`
	Enabled []string `json:"enabled"`
}

func (s Service) Capabilities() Capabilities { return Capabilities{"v1", s.Enabled} }

func (s Service) Ready(ctx context.Context) error { return s.DB.Ping(ctx) }
