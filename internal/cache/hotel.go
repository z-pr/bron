package cache

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/redis/go-redis/v9"

	"github.com/z-pr/bron/internal/domain"
)

const (
	hotelCacheTTL    = 5 * time.Minute
	hotelKeyPrefix   = "hotel:"
	hotelsVersionKey = "hotels:ver"
	hotelsListPrefix = "hotels:"
)

type HotelCache struct {
	r *redis.Client
}

func NewHotelCache(r *redis.Client) HotelCache {
	return HotelCache{r: r}
}

func (c *HotelCache) GetHotel(
	ctx context.Context,
	id uuid.UUID,
) (domain.Hotel, bool, error) {
	b, err := c.r.Get(ctx, hotelKeyPrefix+id.String()).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return domain.Hotel{}, false, nil
		}

		return domain.Hotel{}, false, err
	}

	var h domain.Hotel
	if err := json.Unmarshal(b, &h); err != nil {
		return domain.Hotel{}, false, err
	}

	return h, true, nil
}

func (c *HotelCache) SetHotel(ctx context.Context, h domain.Hotel) error {
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}

	return c.r.Set(ctx, hotelKeyPrefix+h.ID.String(), b, hotelCacheTTL).Err()
}

func (c *HotelCache) GetHotels(
	ctx context.Context,
	offset, limit uint64,
	f domain.HotelFilter,
) ([]domain.Hotel, bool, error) {
	ver, err := c.listVersion(ctx)
	if err != nil {
		return nil, false, err
	}

	b, err := c.r.Get(ctx, hotelsListKey(ver, offset, limit, f)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}

		return nil, false, err
	}

	var hotels []domain.Hotel
	if err := json.Unmarshal(b, &hotels); err != nil {
		return nil, false, err
	}

	return hotels, true, nil
}

func (c *HotelCache) SetHotels(
	ctx context.Context,
	offset, limit uint64,
	f domain.HotelFilter,
	hotels []domain.Hotel,
) error {
	ver, err := c.listVersion(ctx)
	if err != nil {
		return err
	}

	b, err := json.Marshal(hotels)
	if err != nil {
		return err
	}

	return c.r.Set(ctx, hotelsListKey(ver, offset, limit, f), b, hotelCacheTTL).
		Err()
}

func (c *HotelCache) InvalidateHotel(ctx context.Context, id uuid.UUID) error {
	pipe := c.r.Pipeline()

	pipe.Del(ctx, hotelKeyPrefix+id.String())
	pipe.Incr(ctx, hotelsVersionKey)

	_, err := pipe.Exec(ctx)
	return err
}

func (c *HotelCache) InvalidateHotelsList(ctx context.Context) error {
	return c.r.Incr(ctx, hotelsVersionKey).Err()
}

func (c *HotelCache) listVersion(ctx context.Context) (string, error) {
	ver, err := c.r.Get(ctx, hotelsVersionKey).Result()
	if errors.Is(err, redis.Nil) {
		return "0", nil
	}

	return ver, err
}

func hotelsListKey(
	ver string,
	offset, limit uint64,
	f domain.HotelFilter,
) string {
	statuses := make([]string, len(f.Statuses))
	for i, s := range f.Statuses {
		statuses[i] = string(s)
	}

	slices.Sort(statuses)

	var country, city string
	if f.Country.Valid {
		country = f.Country.Val
	}

	if f.City.Valid {
		city = f.City.Val
	}

	return fmt.Sprintf(
		"%s%s:%d:%d:%q:%q:%s",
		hotelsListPrefix,
		ver,
		offset,
		limit,
		country,
		city,
		strings.Join(statuses, ","),
	)
}
