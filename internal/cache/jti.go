// Package cache
package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const jtiKeyPrefix = "revoked_jti:"

type JTIStore struct {
	r *redis.Client
}

func NewJTIStore(r *redis.Client) JTIStore {
	return JTIStore{r: r}
}

func (s *JTIStore) Revoke(
	ctx context.Context,
	jti string,
	ttl time.Duration,
) error {
	if jti == "" || ttl <= 0 {
		return nil
	}

	return s.r.Set(ctx, jtiKeyPrefix+jti, "1", ttl).Err()
}

func (s *JTIStore) IsRevoked(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		return false, nil
	}

	n, err := s.r.Exists(ctx, jtiKeyPrefix+jti).Result()
	if err != nil {
		return false, err
	}

	return n > 0, nil
}
