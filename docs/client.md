# Connections and HTTP requests

## Request flow

~~~mermaid
sequenceDiagram
    participant App as Go application
    participant SDK as Customer A Connection
    participant API as Syrve Cloud
    App->>SDK: Connect(ctx, AppID, ClientSecret, APIKey A)
    SDK->>API: POST /api/v2/access_token
    API-->>SDK: token A and correlationId
    App->>SDK: GetOrganizations(ctx, nil, nil)
    SDK->>API: POST /api/1/organizations with Bearer token A
    API-->>SDK: organizations and correlationId
    App->>SDK: GetOrganizationsSettings(ctx, organizationIds, nil)
    SDK->>API: POST /api/1/organizations/settings with Bearer token A
    API-->>SDK: organizations with settings and correlationId
~~~

| Call | Required | Optional | Result |
| --- | --- | --- | --- |
| `Connect(ctx, cfg)` | Context, UUID `AppID`, `ClientSecret`, and `APIKey` | `BaseURL`, `HTTPTimeout`, `Transport`, `TokenStore`, and `Logger` | Authenticated `*Connection` |
| [GetOrganizations](reference/organizations.md#getorganizations) | Context | Request and timeout. Passing `nil` sends `{}` and uses 15 seconds | `*OrganizationsResponse` with `Organizations` and `CorrelationId` |
| [GetOrganizationsSettings](reference/organizations.md#getorganizationssettings) | Context | Request and timeout. Passing `nil` sends `{}` and uses 15 seconds | `*OrganizationsSettingsResponse` with `Organizations` and `CorrelationId` |

The Syrve `Timeout` header is a processing limit in seconds. `Config.HTTPTimeout` caps each HTTP exchange and defaults to 30 seconds. Set a context deadline to bound the complete SDK operation, including token refresh and retry.

Read settings for an organization using the `Id` from the organization list.

~~~go
settings, err := conn.GetOrganizationsSettings(ctx, &syrvecloud.OrganizationsSettingsRequest{
    OrganizationIds: nullable.NewNullableWithValue([]syrvecloud.UUID{orgID}),
}, new(20))
~~~

Import `github.com/oapi-codegen/nullable` for this example. Optional pointers use `nil` to omit a field and values such as `new(false)` to send an explicit false. `nullable.Nullable[T]` distinguishes omission, explicit JSON null, and a value using its zero value, `NewNullNullable[T]()`, and `NewNullableWithValue(value)` respectively.

## Customer API keys and tokens

Register an application to obtain its `AppID` and `ClientSecret`. Create each customer's `APIKey` in Syrve App under Integrations → API Keys. `Connect` uses `https://api-eu.syrve.live` by default and authenticates with v2 credentials. See [the legacy v1 operation](reference/authorization.md#getaccesstokenv1) for existing API login integrations. [Syrve developer portal](https://developers.syrve.com/portal)

Ten customers can use the same `AppID` and `ClientSecret` with ten different keys. Create one `Connection` per key, store the connections by customer ID, and reuse each one across concurrent requests. Organization access follows the key's permissions.

~~~go
connections := make(map[string]*syrvecloud.Connection, len(apiKeysByCustomer))
for customerID, apiKey := range apiKeysByCustomer {
    connection, err := syrvecloud.Connect(ctx, syrvecloud.Config{
        AppID: appID, ClientSecret: clientSecret, APIKey: apiKey,
        TokenStore: store,
    })
    if err != nil {
        return fmt.Errorf("customer %s: %w", customerID, err)
    }
    connections[customerID] = connection
}
~~~

The connection keeps its latest token in memory. Configure a [Redis or Memcached TokenStore](token-store.md) to reuse tokens after a restart. `Load` uses the API origin, application ID, and SHA-256 digest of the API key. Return a zero token for a cache miss and propagate store errors. Refresh coordination applies within one connection.

Use `conn.AccessToken(ctx)` if an external consumer needs a copy of the token and expiry. A 401 can invalidate that copy before it expires. Call [`RefreshAccessToken(ctx, nil)`](reference/authorization.md#refreshaccesstoken) to request a replacement explicitly.

## Connection methods

Find the typed method in the [operation index](operations.md). Its entry documents the request, response, timeout, and response conditions. Check the returned error before using the success value. Use the generated wire client when you need the underlying HTTP status, headers, or response envelope.

### RMS protocol version

Some finance operations document the optional `X-Resto-Protocol-Version` header for older RMS versions. Use the version required by your RMS. Syrve documents `6.3.1136.0` as its minimum. Set the header with the authenticated wire method on the same connection. The convenience methods continue to accept a timeout in seconds.

~~~go
version := "6.3.1136.0"
resp, err := conn.FinanceV1AccountListWithResponse(ctx, &syrvecloud.FinanceV1AccountListParams{
    Timeout: new(15),
    XRestoProtocolVersion: &version,
}, request)
if err != nil {
    return err
}
accounts := resp.JSON200
~~~

[Account list signature and request](reference/finance-account.md#listfinanceaccountsv1)

## Errors and retries

Typed requests can be replayed. On HTTP 401 from a protected operation, the SDK exchanges credentials for a new token, saves it, and retries the request once. A second 401 is returned as `*APIError`. A streaming body without `GetBody` cannot be replayed. For a state-changing operation with an uncertain result, check the operation's state before resubmitting. [Error handling](errors.md)
