# syrveCloudApi

A Go 1.27.4 SDK for Syrve Cloud EU. It provides typed methods for all 420 operations in the published API, manages tokens per API key, and returns structured HTTP errors.

~~~bash
go get github.com/igorpooh1978/syrveCloudApi@v0.1.0
~~~

~~~go
conn, err := syrvecloud.Connect(ctx, syrvecloud.Config{
    AppID: appID, ClientSecret: clientSecret, APIKey: customerAPIKey,
})
if err != nil {
    return err
}
orgs, err := conn.GetOrganizations(ctx, nil, nil)
if err != nil {
    return err
}
fmt.Println(len(orgs.Organizations))
~~~

Import `github.com/igorpooh1978/syrveCloudApi` and `fmt` for this example. `Connect` authenticates through `POST /api/v2/access_token`. `GetOrganizations` sends the token in the Bearer header and uses the default Syrve timeout of 15 seconds. [Developer portal](https://developers.syrve.com/portal) · [Syrve Cloud API](https://api-eu.syrve.live/docs)

Use the same connection for [menus](docs/reference/menu.md), [orders](docs/reference/orders.md#createorderv1), [catalog products](docs/reference/nomenclature-nomenclatureproduct.md#listnomenclatureproductsv2), and [finance](docs/reference/finance-account.md#listfinanceaccountsv1).

## Documentation

| Task | Reference |
| --- | --- |
| Connect, list organizations, and read settings | [Connection guide](docs/client.md) · [Runnable example](examples/organizations/main.go) |
| Use separate keys and tokens per customer | [Customer API keys and tokens](docs/client.md#customer-api-keys-and-tokens) |
| Reuse a token across restarts and refresh after HTTP 401 | [Redis and Memcached examples](docs/token-store.md) |
| Page iterators, full-list methods, and rate limits | [Paginated operations](docs/pagination-methods.md) · [Examples](docs/pagination.md) |
| Diagnose unsuccessful requests | [APIError and HTTP statuses](docs/errors.md) |
| Connect application logging | [SDK logging](docs/logging.md) |
| Find request and response models, fields, and examples | [All operations](docs/operations.md) · [Nested models](docs/reference/models.md) |
| Check OpenAPI and regenerate the SDK | [Maintenance guide](docs/maintenance.md) |
| Work with the SDK using a coding agent | [AGENTS.md](AGENTS.md) · [Syrve Cloud SDK skill](.agents/skills/syrve-cloud-sdk/SKILL.md) |

Use `go test ./...` to run the contract tests against a local HTTPS server. To run the organizations example against Syrve, set `SYRVE_APP_ID`, `SYRVE_CLIENT_SECRET`, and `SYRVE_API_KEY`, then run `go run ./examples/organizations`. Set `SYRVE_BASE_URL` for a different trusted API origin.

## License

[MIT](LICENSE)

## SDK work

[Active](https://github.com/igorpooh1978/syrveCloudApi/issues?q=is%3Aissue+is%3Aopen+label%3A%22status%3Aactive%22) · [Planned](https://github.com/igorpooh1978/syrveCloudApi/issues?q=is%3Aissue+is%3Aopen+label%3A%22status%3Aplanned%22) · [Completed](https://github.com/igorpooh1978/syrveCloudApi/issues?q=is%3Aissue+is%3Aclosed+reason%3Acompleted) · [Changelog](CHANGELOG.md)
