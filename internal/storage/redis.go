package storage

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

func NewRedisClient(
	ctx context.Context,
	addr, password string,
	db int,
) (*redis.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	c := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		return nil, err
	}

	return c, nil
}
