package ratelimit

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis is a fixed-window limiter backed by Redis, shared across instances.
type Redis struct {
	client *redis.Client
}

// incrWindow atomically increments the counter and sets the window TTL on the
// first increment, so the window starts when the first request arrives and
// resets cleanly when it expires.
var incrWindow = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
  redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return current
`)

func newRedis(ctx context.Context, url string) (*Redis, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(opt)
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &Redis{client: client}, nil
}

// Allow implements Limiter. On any Redis error it fails open (returns true).
func (r *Redis) Allow(ctx context.Context, key string, rule Rule) bool {
	if rule.Limit <= 0 {
		return true
	}
	n, err := incrWindow.Run(ctx, r.client,
		[]string{"ratelimit:" + key}, rule.Window.Milliseconds()).Int64()
	if err != nil {
		return true
	}
	return n <= int64(rule.Limit)
}

// Close releases the Redis connection.
func (r *Redis) Close() error { return r.client.Close() }
