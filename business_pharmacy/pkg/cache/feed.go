package cache

import (
	"context"
	"encoding/json"
	"math/rand"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func ShuffleIDs(ids []uint, seed int64) []uint {
	out := append([]uint(nil), ids...)
	r := rand.New(rand.NewSource(seed))
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func ReorderByIDs[T any](items []T, ids []uint, idOf func(T) uint) []T {
	index := make(map[uint]T, len(items))
	for _, it := range items {
		index[idOf(it)] = it
	}
	out := make([]T, 0, len(ids))
	for _, id := range ids {
		if it, ok := index[id]; ok {
			out = append(out, it)
		}
	}
	return out
}

func PageIDs(ids []uint, page, limit int) []uint {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	start := (page - 1) * limit
	if start >= len(ids) {
		return nil
	}
	end := start + limit
	if end > len(ids) {
		end = len(ids)
	}
	return ids[start:end]
}

func NewFeedSession() string {
	return uuid.NewString()
}

// SessionFeed returns a shuffled ID list for one session. loadSample is called
// at most once per filter/epoch (shared pool), then shuffled per session.
func SessionFeed(ctx context.Context, session, qhash string, seed int64, loadSample func() ([]uint, error)) ([]uint, error) {
	epoch := Epoch(ctx)
	feedKey := FeedKey(session, qhash, epoch)
	if ids, ok := listIDs(ctx, feedKey); ok {
		return ids, nil
	}
	sample, err := sampleIDs(ctx, qhash, epoch, loadSample)
	if err != nil {
		return nil, err
	}
	shuffled := ShuffleIDs(sample, seed)
	storeIDs(ctx, feedKey, shuffled, TTLFeed)
	return shuffled, nil
}

func sampleIDs(ctx context.Context, qhash string, epoch int64, load func() ([]uint, error)) ([]uint, error) {
	key := CatalogSampleKey(qhash, epoch)
	if ids, ok := GetJSON[[]uint](ctx, key); ok && len(ids) > 0 {
		return ids, nil
	}
	ids, err, _ := flight.Do("sample:"+key, func() (any, error) {
		if cached, ok := GetJSON[[]uint](ctx, key); ok && len(cached) > 0 {
			return cached, nil
		}
		loaded, err := load()
		if err != nil {
			return loaded, err
		}
		if len(loaded) > FeedPoolSize {
			loaded = loaded[:FeedPoolSize]
		}
		SetJSON(ctx, key, loaded, TTLSample)
		return loaded, nil
	})
	if err != nil {
		return nil, err
	}
	return ids.([]uint), nil
}

func listIDs(ctx context.Context, key string) ([]uint, bool) {
	c := Client()
	if c == nil {
		return nil, false
	}
	raw, err := c.LRange(ctx, key, 0, int64(FeedPoolSize)).Result()
	noteErr(err)
	if err != nil || len(raw) == 0 {
		return nil, false
	}
	ids := make([]uint, 0, len(raw))
	for _, s := range raw {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, uint(n))
	}
	return ids, len(ids) > 0
}

func storeIDs(ctx context.Context, key string, ids []uint, ttl time.Duration) {
	if len(ids) == 0 {
		return
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = strconv.FormatUint(uint64(id), 10)
	}
	if raw != nil && Enabled() {
		_, err := raw.Pipelined(ctx, func(p redis.Pipeliner) error {
			p.Del(ctx, key)
			p.RPush(ctx, key, args...)
			p.Expire(ctx, key, ttl)
			return nil
		})
		noteErr(err)
		return
	}
	c := Client()
	if c == nil {
		return
	}
	b, _ := json.Marshal(ids)
	noteErr(c.Set(ctx, key, b, ttl).Err())
}
