# Подключение и HTTP-запросы

## Цепочка вызовов

```mermaid
sequenceDiagram
    participant App as Бэкенд Go
    participant SDK as Connection клиента A
    participant API as Syrve Cloud
    App->>SDK: Connect(ctx, AppID, ClientSecret, APIKey A)
    SDK->>API: POST /api/v2/access_token
    API-->>SDK: token A + correlationId
    App->>SDK: GetOrganizations(ctx, nil, nil)
    SDK->>API: POST /api/1/organizations · Bearer token A · Timeout 15
    API-->>SDK: organizations[] + correlationId
    App->>SDK: GetOrganizationsSettings(ctx, organizationIds, nil)
    SDK->>API: POST /api/1/organizations/settings · Bearer token A · Timeout 15
    API-->>SDK: organizations[] с настройками + correlationId
```

| Вызов SDK | Обязательные параметры | Необязательные параметры | Результат |
| --- | --- | --- | --- |
| `Connect(ctx, cfg)` | `ctx`, `cfg.AppID` (UUID), `cfg.ClientSecret`, `cfg.APIKey` | `BaseURL`, `HTTPTimeout`, `Transport`, `TokenStore`, `Logger` | `*Connection` с действующим токеном |
| `GetOrganizations(ctx, request, timeoutSeconds)` | `ctx`. SDK подставляет Bearer-токен | `request` (`nil` отправляет `{}`), `timeoutSeconds` (`nil` использует 15). Поля тела `organizationIds`, `returnAdditionalInfo`, `includeDisabled`, `returnExternalData` | `*OrganizationsResponse` с `Organizations` и `CorrelationId` |
| `GetOrganizationsSettings(ctx, request, timeoutSeconds)` | `ctx`. SDK подставляет Bearer-токен | `request` (`nil` отправляет `{}`), `timeoutSeconds` (`nil` использует 15). Поля тела `organizationIds`, `includeDisabled`, `parameters`, `returnExternalData` | `*OrganizationsSettingsResponse` с `Organizations` и `CorrelationId` |

`Timeout` — время обработки запроса Syrve в секундах. `Config.HTTPTimeout` — клиентский лимит одного HTTP-обмена, по умолчанию 30 секунд. Дедлайн `ctx` ограничивает всю цепочку вызова, включая обновление токена и повтор. [Организации и терминалы в Syrve Cloud](https://api-eu.syrve.live/docs)

Для вызова настроек выбранной организации передайте её `Id` из предыдущего ответа.

```go
settings, err := conn.GetOrganizationsSettings(ctx, &syrvecloud.OrganizationsSettingsRequest{
    OrganizationIds: nullable.NewNullableWithValue([]syrvecloud.UUID{orgID}),
}, new(20))
```

`nullable` — пакет `github.com/oapi-codegen/nullable`. В моделях указатели обозначают необязательные поля. Например, `nil` пропускает поле, а `new(false)` отправляет `false`. `nullable.Nullable[T]` различает отсутствующее поле (нулевое Go-значение), JSON `null` (`nullable.NewNullNullable[T]()`) и заданное значение (`nullable.NewNullableWithValue(value)`). Обязательность вложенных и составных полей проверяйте по соответствующим Go-типам и OpenAPI.

## Ключи и токены клиентов

Зарегистрируйте приложение в портале для разработчиков Syrve. Сохраните выданные `AppID` и `ClientSecret`. В Syrve App создайте отдельный `APIKey` для каждой клиентской интеграции в разделе «Интеграции → API Keys». SDK по умолчанию использует `https://api-eu.syrve.live`. [Портал Syrve](https://developers.syrve.com/portal)

Для новых приложений используйте авторизацию v2 через `Connect`. Устаревший обмен по `apiLogin` остаётся в [справочнике v1](reference/authorization.md#getaccesstokenv1).

У одного приложения общие `AppID` и `ClientSecret`. Для десяти клиентов передайте их в десять вызовов `Connect` с десятью разными `APIKey`. Сохраните подключения в бэкенде по ID клиента. Одно подключение можно использовать параллельно. Список организаций в ответе определяется правами переданного API-ключа.

```go
connections := make(map[string]*syrvecloud.Connection, len(apiKeysByCustomer))
for customerID, apiKey := range apiKeysByCustomer {
    connection, err := syrvecloud.Connect(ctx, syrvecloud.Config{
        AppID: appID, ClientSecret: clientSecret, APIKey: apiKey,
        TokenStore: store, // nil оставляет кэш в памяти
    })
    if err != nil {
        return fmt.Errorf("customer %s: %w", customerID, err)
    }
    connections[customerID] = connection
}
```

В памяти хранится текущий токен. Для хранения между перезапусками передайте собственный `TokenStore`. Он получает `TokenScope` с HTTPS-адресом, `AppID` и SHA-256 от `APIKey`. Используйте весь scope как ключ, сохраняйте `Token.Value` в защищённом хранилище с TTL до `Token.ExpiresAt` и возвращайте нулевой `Token` при промахе. SDK вызывает `Load` при подключении и `Save` после обмена учётных данных. Ошибки хранилища возвращаются вызывающему коду. Несколько экземпляров приложения могут использовать общий store, но координация обновления выполняется внутри каждого подключения.

Для готовых адаптеров и сценария повторного запроса после `401` смотрите [примеры TokenStore для Redis и Memcached](token-store.md).

Если внешнему потребителю нужен сам токен, вызовите `conn.AccessToken(ctx)`. Метод возвращает копию с датой истечения. Для запросов через SDK эту копию передавать не требуется. После `401` сохранённая копия может устареть раньше `ExpiresAt`. Для явного запроса нового токена через тот же API-ключ используйте [`RefreshAccessToken(ctx, nil)`](reference/authorization.md#refreshaccesstoken). [Срок действия токена Syrve](https://api-eu.syrve.live/docs)

## Методы Connection

В [индексе операций](operations.md) можно найти метод по HTTP-пути, Go-имени или группе. У каждой операции есть раздел с сигнатурой, ссылками на Go-типы, описаниями полей, примерами запроса и ответа, условиями HTTP-статусов. Версия в конце имени, например `V2`, соответствует версии маршрута Syrve Cloud.

```go
products, err := conn.ListNomenclatureProductsV2(ctx,
    syrvecloud.NomenclatureV2ProductListRequest{Limit: new(100)}, nil,
)
if err != nil {
    return err
}
```

`ListNomenclatureProductsV2` возвращает `*NomenclatureProductListResponse`. Для [создания товара](reference/nomenclature-nomenclatureproduct.md#createnomenclatureproductv2) метод возвращает модель ответа HTTP 201. Вызов с документированным пустым ответом, например [обновление ссылки отслеживания](reference/deliveries-create-and-update.md#updatedeliverytrackinglinkv1), возвращает `error`.

Для методов с заголовком `Timeout` передайте указатель на число секунд. При `nil` SDK подставляет 15. Для методов с указателем на необязательный запрос документация уточняет, что уходит при `nil`. У `GetOrganizations` и `GetOrganizationsSettings` это `{}`, у остальных методов с необязательным телом тело отсутствует. Обязательные поля переданного JSON указаны в таблице параметров.

В примерах справочника для чтения образца JSON используется пакет `encoding/json`. Определения вложенных типов открываются по ссылкам прямо из таблиц полей.

Для доступа к HTTP-статусу, заголовкам и байтам ответа используйте сгенерированные методы `…WithResponse`. Они доступны на том же `Connection`. Их `JSON200`, `JSON201` и другие поля соответствуют документированным статусам.

## Ошибки и повторы

Проверяйте `err` перед доступом к результату. [Что возвращает SDK при каждом исходе](errors.md#как-читать-результат) и [когда возникает конкретный HTTP-статус](errors.md#когда-возникает-каждый-статус).

При HTTP `401` клиент получает токен заново с теми же учётными данными и один раз повторяет исходный запрос. Параллельные вызовы одного подключения используют одно обновление. SDK также обновляет токен при обращении менее чем за пять минут до расчётного истечения. Для потокового тела без `GetBody` повтор недоступен. Остальные HTTP-ошибки и сетевые ошибки возвращаются сразу.

```go
var apiErr *syrvecloud.APIError
if errors.As(err, &apiErr) {
    log.Printf("Syrve HTTP %d, code=%s, correlationId=%s",
        apiErr.StatusCode, apiErr.Code, apiErr.CorrelationID)
}
```

`APIError` содержит HTTP-статус, коды `Code` и `ErrorCode`, диагностические `Message` и `Details`, `CorrelationID`, исходный заголовок `RetryAfter`. При ответе шлюза без JSON остаются HTTP-статус и доступные заголовки. Сетевые ошибки и отмена контекста доступны через `errors.As` и `errors.Is`. [Форматы ошибок Syrve](https://api-eu.syrve.live/docs)

Для журналирования HTTP-вызовов и событий сессии подключите логгер приложения через [Config.Logger](logging.md).
