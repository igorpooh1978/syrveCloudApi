# TokenStore в Redis и Memcached

## Подключение и обновление

1. Создайте `Connection` через `Connect` с `Config.TokenStore`. SDK вызовет `Load` с ключом клиента. После перезапуска можно использовать сохранённый токен, если его значение заполнено и до `ExpiresAt` больше пяти минут.
2. Если ключа в кэше нет или токен пора обновить, SDK получит токен по `AppID`, `ClientSecret` и `APIKey`. Затем вызовет `Save`. Эти учётные данные нужны и при запуске с заполненным кэшем.
3. Если типизированный API-запрос вернул `401`, SDK получит новый токен, сохранит его по тому же ключу и один раз повторит запрос с новым Bearer-токеном. Если обновление, запись в кэш или повтор завершились ошибкой, вызов вернёт её. Повторный `401` возвращается как [`APIError`](errors.md#http-401).

Один кэш можно использовать для всех клиентов. В ключ входят адрес API, `AppID` и хеш клиентского `APIKey` из `TokenScope`. Значение содержит `Token.Value` и `Token.ExpiresAt`. TTL ограничивает срок хранения записи в кэше, а `ExpiresAt` позволяет SDK решать, пора ли обновлять токен. SDK координирует параллельное обновление токена в рамках одного `Connection`.

Используйте закрытый кэш приложения. Храните токен как секрет. Промах `Load` возвращает `Token{}, nil`. Ошибки сети, записи и декодирования возвращайте вызывающему коду. [Контракт подключения](client.md#ключи-и-токены-клиентов) · [Обработка ошибок](errors.md)

## Общий ключ

Сохраните код как `tokencache/key.go` в своём приложении. Выберите один из адаптеров ниже и положите его в тот же пакет.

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

Добавьте клиент `go get github.com/redis/go-redis/v9` в модуль приложения. Сохраните пример как `tokencache/redis.go`. Redis возвращает `redis.Nil` при отсутствии ключа. `Set` записывает значение и TTL одной командой. [Ошибки go-redis](https://redis.io/docs/latest/develop/clients/go/error-handling/)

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

Передайте уже настроенный `*redis.Client` приложения. Для учёта дедлайна контекста при вводе-выводе включите `redis.Options.ContextTimeoutEnabled`. [Настройка таймаутов go-redis](https://redis.io/docs/latest/develop/clients/go/error-handling/#context-deadline-errors)

~~~go
store := tokencache.RedisStore{Client: redisClient}
~~~

## Memcached

Добавьте клиент `go get github.com/bradfitz/gomemcache/memcache` в модуль приложения. Сохраните пример как `tokencache/memcached.go`. Memcached возвращает `memcache.ErrCacheMiss` при отсутствии ключа. TTL задаётся целыми секундами. Значение `0` отключает истечение, поэтому пример пропускает запись при остатке меньше секунды. [Пакет memcache](https://pkg.go.dev/github.com/bradfitz/gomemcache/memcache) · [Правила TTL Memcached](https://docs.memcached.org/protocols/basic/)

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

`Get` и `Set` в этом клиенте не принимают `context.Context`. Адаптер проверяет отмену перед вызовом. Для сетевых операций задайте `memcache.Client.Timeout` при создании клиента.

~~~go
memcachedClient := memcache.New(os.Getenv("MEMCACHED_ADDR"))
memcachedClient.Timeout = 2 * time.Second
store := tokencache.MemcachedStore{Client: memcachedClient}
~~~

## Вызов SDK

Передайте выбранный `store` в функцию ниже. Вызывайте её при запуске для каждого клиента с его `apiKey`. Используйте тот же объект `Connection` для следующих запросов этого клиента.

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

`GetOrganizations` автоматически использует сохранённый или обновлённый токен. Поля `orgs` и возможные HTTP-ответы описаны в [справочнике GetOrganizations](reference/organizations.md#getorganizations).
