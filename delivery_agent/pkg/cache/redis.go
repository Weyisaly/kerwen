package cache

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	breakerOpenAfter = 5
	breakerHold      = 15 * time.Second
)

var (
	rdb          redis.Cmdable
	raw          *redis.Client
	failCount    atomic.Int32
	openUntil    atomic.Int64
	connectTried atomic.Bool
)

// Connect reads REDIS_ADDR. Missing or unreachable Redis does not stop the API.
func Connect() {
	if connectTried.Swap(true) {
		return
	}
	addr := strings.TrimSpace(os.Getenv("REDIS_ADDR"))
	if addr == "" || strings.EqualFold(os.Getenv("REDIS_ENABLED"), "false") {
		log.Print("redis: disabled (set REDIS_ADDR to enable)")
		return
	}
	db := 0
	if v := strings.TrimSpace(os.Getenv("REDIS_DB")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			db = n
		}
	}
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     os.Getenv("REDIS_PASSWORD"),
		DB:           db,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
		DialTimeout:  500 * time.Millisecond,
		PoolSize:     32,
		MinIdleConns: 4,
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Printf("redis: unavailable, using PostgreSQL (%v)", err)
		_ = client.Close()
		return
	}
	raw = client
	rdb = client
	log.Printf("redis: connected (%s)", addr)
}

func Enabled() bool {
	return rdb != nil && !breakerOpen()
}

func Client() redis.Cmdable {
	if !Enabled() {
		return nil
	}
	return rdb
}

func noteErr(err error) {
	if err == nil || err == redis.Nil {
		failCount.Store(0)
		return
	}
	n := failCount.Add(1)
	if n >= breakerOpenAfter {
		openUntil.Store(time.Now().Add(breakerHold).UnixNano())
	}
}

func breakerOpen() bool {
	until := openUntil.Load()
	if until == 0 {
		return false
	}
	if time.Now().UnixNano() < until {
		return true
	}
	openUntil.Store(0)
	failCount.Store(0)
	return false
}
