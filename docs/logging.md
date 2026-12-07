# SDK logging

Pass an application logger as `syrvecloud.Config.Logger`. Use a `*slog.Logger` or an adapter to your logging system. Each event carries a context, level, name, and structured attributes. A nil logger disables SDK logging.

```go
var level slog.LevelVar
level.Set(slog.LevelInfo)
logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
    Level: &level,
    ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
        if len(groups) == 0 && attr.Key == slog.LevelKey && attr.Value.Any() == syrvecloud.LevelTrace {
            return slog.String(slog.LevelKey, "TRACE")
        }
        return attr
    },
}))

conn, err := syrvecloud.Connect(ctx, syrvecloud.Config{
    AppID:        os.Getenv("SYRVE_APP_ID"),
    ClientSecret: os.Getenv("SYRVE_CLIENT_SECRET"),
    APIKey:       os.Getenv("SYRVE_API_KEY"),
    Logger:       logger,
})
if err != nil {
    return err
}
_, err = conn.GetOrganizations(ctx, nil, nil)
return err
```

Import `log/slog`, `os`, and `github.com/igorpooh1978/syrveCloudApi`. Call `level.Set(syrvecloud.LevelTrace)` to enable trace events. `ReplaceAttr` displays that level as `TRACE`. Without it, the standard handler displays `DEBUG-4`.

## Levels

| Level | Events |
| --- | --- |
| `TRACE` | `syrvecloud.http.start` before each HTTP attempt |
| `DEBUG` | HTTP 2xx, request cancellation, or a retry after token refresh |
| `INFO` | Connection ready or token refreshed |
| `WARN` | HTTP 3xx or 4xx, including rejected auth and rate limits |
| `ERROR` | HTTP 5xx, network failure, or HTTP transport timeout |

## Diagnostic fields

| Field | Meaning |
| --- | --- |
| `operation` | Method and path in the operation catalog. Paths outside the catalog use `unknown` |
| `http_status` | Status of the HTTP response |
| `duration_ms` | Time to response headers or a transport error |
| `reason` | Retry reason, currently `token_refresh` |
| `error_kind` | Transport category `canceled`, `timeout`, or `transport` |

SDK events omit credentials, tokens, full URLs, URL parameters, headers, request and response bodies, and arbitrary error text. The application still receives [`APIError`](errors.md#apierror-fields) and can select which diagnostic fields to log.

A custom adapter implements `Enabled(context.Context, slog.Level) bool` and `LogAttrs(context.Context, slog.Level, string, ...slog.Attr)`. Calls may be concurrent. [Logger interface](../logging.go) · [Go slog](https://pkg.go.dev/log/slog)
