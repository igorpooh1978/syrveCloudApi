# TokenStore with Redis and Memcached

## Restore and refresh a token

1. Call `Connect` with `Config.TokenStore`. The SDK calls `Load` for that customer's scope. A saved token can survive a process restart and is reused when its value is nonempty and more than five minutes remain before `ExpiresAt`.
2. On a cache miss or near expiry, the SDK exchanges `AppID`, `ClientSecret`, and `APIKey` for a new token and calls `Save`. Supply these credentials even with a populated cache.
3. On HTTP 401 from a typed API request, the SDK fetches a new token, saves it under the same key, and retries the request once. The request returns any error from refresh, cache storage, or the retry. A second 401 is an [`APIError`](errors.md#http-401).

One cache can serve multiple customers. The key incorporates every field in `TokenScope`, including the API origin, application ID, and API key digest. Store both `Token.Value` and `Token.ExpiresAt`. The TTL limits retention, and the expiry timestamp lets the SDK decide when to refresh. Refreshes are coordinated within one `Connection`.

Keep cached tokens private. Return `Token{}, nil` on a miss, and propagate transport, storage, and decoding errors. [Connection guide](client.md#customer-api-keys-and-tokens) · [Error handling](errors.md)

## Shared cache key

Save this file as `tokencache/key.go` in the application. Put the adapter you use in the same package.

~~~go
package tokencache

import (
	"crypto/sha256"
	"encoding/hex"

	syrvecloud "github.com/igorpooh1978/syrveCloudApi"
)

func key(scope syrvecloud.TokenScope) string {
	sum := sha256.Sum256([]byte(scope.BaseURL + "\x00" + scope.AppID + "\x00" + scope.APIKeySHA256))
	return "syrvecloud:token:v1:" + hex.EncodeToString(sum[:])
}
~~~

## Redis

Run `go get github.com/redis/go-redis/v9` in the application module. Save the adapter as `tokencache/redis.go`. Redis returns `redis.Nil` on a cache miss. `Set` stores the value and TTL in the same command. [go-redis error handling](https://redis.io/docs/latest/develop/clients/go/error-handling/)

~~~go
package tokencache

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	syrvecloud "github.com/igorpooh1978/syrveCloudApi"
	"github.com/redis/go-redis/v9"
)

// RedisStore keeps Syrve Cloud tokens in Redis.
type RedisStore struct {
	Client *redis.Client
}

// Load reads the cached token or returns a zero token on a cache miss.
func (s RedisStore) Load(ctx context.Context, scope syrvecloud.TokenScope) (syrvecloud.Token, error) {
	data, err := s.Client.Get(ctx, key(scope)).Bytes()
	if errors.Is(err, redis.Nil) {
		return syrvecloud.Token{}, nil
	}
	if err != nil {
		return syrvecloud.Token{}, err
	}
	var token syrvecloud.Token
	err = json.Unmarshal(data, &token)
	return token, err
}

// Save writes the token with a TTL limited by its expiry time.
func (s RedisStore) Save(ctx context.Context, scope syrvecloud.TokenScope, token syrvecloud.Token) error {
	ttl := time.Until(token.ExpiresAt).Truncate(time.Millisecond)
	if ttl <= 0 {
		return nil
	}
	data, err := json.Marshal(token)
	if err != nil {
		return err
	}
	return s.Client.Set(ctx, key(scope), data, ttl).Err()
}
~~~

Use the configured `*redis.Client` from the application. Enable `redis.Options.ContextTimeoutEnabled` if you want command context deadlines applied to socket I/O. [go-redis context deadlines](https://redis.io/docs/latest/develop/clients/go/error-handling/#context-deadline-errors)

~~~go
store := tokencache.RedisStore{Client: redisClient}
~~~

## Memcached

Run `go get github.com/bradfitz/gomemcache/memcache` in the application module. Save the adapter as `tokencache/memcached.go`. The client returns `memcache.ErrCacheMiss` on a miss. Memcached uses whole seconds for TTL and treats zero as no expiration. The adapter skips a write when less than one second remains. [Go memcache package](https://pkg.go.dev/github.com/bradfitz/gomemcache/memcache) · [Memcached expiration](https://docs.memcached.org/protocols/basic/)

~~~go
package tokencache

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/bradfitz/gomemcache/memcache"
	syrvecloud "github.com/igorpooh1978/syrveCloudApi"
)

// MemcachedStore keeps Syrve Cloud tokens in Memcached.
type MemcachedStore struct {
	Client *memcache.Client
}

// Load reads the cached token or returns a zero token on a cache miss.
func (s MemcachedStore) Load(ctx context.Context, scope syrvecloud.TokenScope) (syrvecloud.Token, error) {
	if err := ctx.Err(); err != nil {
		return syrvecloud.Token{}, err
	}
	item, err := s.Client.Get(key(scope))
	if errors.Is(err, memcache.ErrCacheMiss) {
		return syrvecloud.Token{}, nil
	}
	if err != nil {
		return syrvecloud.Token{}, err
	}
	var token syrvecloud.Token
	err = json.Unmarshal(item.Value, &token)
	return token, err
}

// Save writes the token using a relative TTL in whole seconds.
func (s MemcachedStore) Save(ctx context.Context, scope syrvecloud.TokenScope, token syrvecloud.Token) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ttlSeconds := time.Until(token.ExpiresAt) / time.Second
	if ttlSeconds <= 0 {
		return nil
	}
	data, err := json.Marshal(token)
	if err != nil {
		return err
	}
	const maxRelativeTTL = 30 * 24 * 60 * 60
	return s.Client.Set(&memcache.Item{
		Key:        key(scope),
		Value:      data,
		Expiration: int32(min(ttlSeconds, maxRelativeTTL)),
	})
}
~~~

The client's `Get` and `Set` methods do not take a context. The adapter checks for cancellation before each call. Configure `memcache.Client.Timeout` to bound network I/O.

~~~go
memcachedClient := memcache.New(os.Getenv("MEMCACHED_ADDR"))
memcachedClient.Timeout = 2 * time.Second
store := tokencache.MemcachedStore{Client: memcachedClient}
~~~

## Call the SDK

Pass the selected `store` into this function for each customer's API key at application startup. Reuse the resulting `Connection` for that customer's subsequent requests.

~~~go
func connectCustomer(
	ctx context.Context,
	appID, clientSecret, apiKey string,
	store syrvecloud.TokenStore,
) (*syrvecloud.Connection, error) {
	return syrvecloud.Connect(ctx, syrvecloud.Config{
		AppID:        appID,
		ClientSecret: clientSecret,
		APIKey:       apiKey,
		TokenStore:   store,
	})
}
~~~

~~~go
conn, err := connectCustomer(ctx, appID, clientSecret, apiKey, store)
if err != nil {
	return err
}
orgs, err := conn.GetOrganizations(ctx, nil, nil)
if err != nil {
	return err
}
~~~

`GetOrganizations` uses the restored or refreshed token automatically. See [the operation reference](reference/organizations.md#getorganizations) for the returned fields and HTTP responses.
