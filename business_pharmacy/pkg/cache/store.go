package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

var flight singleflight.Group

func GetBytes(ctx context.Context, key string) ([]byte, bool) {
	c := Client()
	if c == nil {
		return nil, false
	}
	val, err := c.Get(ctx, key).Bytes()
	noteErr(err)
	if err != nil {
		return nil, false
	}
	return val, true
}

func SetJSON(ctx context.Context, key string, value any, ttl time.Duration) {
	c := Client()
	if c == nil {
		return
	}
	b, err := json.Marshal(value)
	if err != nil {
		return
	}
	noteErr(c.Set(ctx, key, b, ttl).Err())
}

func GetJSON[T any](ctx context.Context, key string) (T, bool) {
	var zero T
	b, ok := GetBytes(ctx, key)
	if !ok {
		return zero, false
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return zero, false
	}
	return out, true
}

// GetOrSetJSON is cache-aside. Redis misses and Redis failures both call load.
func GetOrSetJSON[T any](ctx context.Context, key string, ttl time.Duration, load func() (T, error)) (T, error) {
	if v, ok := GetJSON[T](ctx, key); ok {
		return v, nil
	}
	v, err, _ := flight.Do(key, func() (any, error) {
		if v, ok := GetJSON[T](ctx, key); ok {
			return v, nil
		}
		loaded, err := load()
		if err != nil {
			return loaded, err
		}
		SetJSON(ctx, key, loaded, ttl)
		return loaded, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return v.(T), nil
}

func InvalidateKeys(ctx context.Context, keys ...string) {
	c := Client()
	if c == nil || len(keys) == 0 {
		return
	}
	noteErr(c.Del(ctx, keys...).Err())
}

// InvalidatePattern deletes keys matching glob (SCAN, COUNT 200). Prefer epoch
// bumps for high-cardinality customer keys.
func InvalidatePattern(ctx context.Context, pattern string) {
	c := Client()
	if c == nil || pattern == "" {
		return
	}
	scanner, ok := c.(interface {
		Scan(ctx context.Context, cursor uint64, match string, count int64) *redis.ScanCmd
	})
	if !ok {
		return
	}
	var cursor uint64
	for {
		keys, next, err := scanner.Scan(ctx, cursor, pattern, 200).Result()
		noteErr(err)
		if err != nil {
			return
		}
		if len(keys) > 0 {
			noteErr(c.Del(ctx, keys...).Err())
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

func Epoch(ctx context.Context) int64 {
	c := Client()
	if c == nil {
		return 0
	}
	n, err := c.Get(ctx, CatalogEpochKey()).Int64()
	if err == redis.Nil {
		return 0
	}
	noteErr(err)
	if err != nil {
		return 0
	}
	return n
}

func BumpEpoch(ctx context.Context) {
	c := Client()
	if c == nil {
		return
	}
	noteErr(c.Incr(ctx, CatalogEpochKey()).Err())
}
