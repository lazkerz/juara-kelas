// Package platform: koneksi dan konfigurasi bersama (PostgreSQL, Redis).
package platform

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Deps struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
}

// Open membuat pool DB dan klien Redis, lalu memastikan keduanya terjangkau.
func Open(ctx context.Context, c Config) (*Deps, error) {
	db, err := pgxpool.New(ctx, c.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	ro, err := redis.ParseURL(c.RedisURL)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("redis: %w", err)
	}
	d := &Deps{DB: db, Redis: redis.NewClient(ro)}
	if err := d.Ping(ctx); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *Deps) Ping(ctx context.Context) error {
	if err := d.DB.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	if err := d.Redis.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	return nil
}

func (d *Deps) Close() {
	d.DB.Close()
	d.Redis.Close()
}
