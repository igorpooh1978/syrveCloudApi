# Логирование SDK

Передайте логгер приложения в `syrvecloud.Config.Logger`. Подходит `*slog.Logger` или адаптер к своему сборщику. SDK передаёт контекст вызова, уровень, имя события и структурированные поля. Если `Logger` равен `nil`, SDK работает без вывода логов.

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

Импорты для примера — `log/slog`, `os` и `github.com/igorpooh1978/syrveCloudApi`. Чтобы временно включить подробный вывод, вызовите `level.Set(syrvecloud.LevelTrace)`. `ReplaceAttr` задаёт отображаемое имя `TRACE`. Стандартный обработчик без этой настройки отображает уровень как `DEBUG-4`.

## Уровни

| Уровень | Что приходит |
| --- | --- |
| `TRACE` | `syrvecloud.http.start` перед каждой HTTP-попыткой |
| `DEBUG` | HTTP-ответ `2xx`, отмена вызова и решение повторить запрос после обновления токена |
| `INFO` | Подключение готово или получен новый токен |
| `WARN` | HTTP-ответ `3xx` или `4xx`, включая отклонённую авторизацию и лимит вызовов |
| `ERROR` | HTTP-ответ `5xx`, сбой сети или таймаут HTTP-транспорта |

## Диагностические поля

| Поле | Содержание |
| --- | --- |
| `operation` | HTTP-метод и путь из официального каталога. Для изменённого пользовательским редактором пути вне каталога используется `unknown` |
| `http_status` | Статус полученного HTTP-ответа |
| `duration_ms` | Время попытки до получения заголовков ответа или транспортной ошибки |
| `reason` | Причина повторной попытки. Сейчас `token_refresh` |
| `error_kind` | Категория транспортного сбоя: `canceled`, `timeout` или `transport` |

SDK формирует события из перечисленных полей. Учётные данные, токены, URL целиком, параметры URL, заголовки, тела запросов и ответов и произвольный текст ошибок в события SDK не попадают. Для разбора конкретного сбоя вызывающий код по-прежнему получает [`APIError`](errors.md#поля-apierror). Приложение выбирает, какие поля ошибки допустимо записывать в его собственный журнал.

Собственный адаптер реализует методы `Enabled(context.Context, slog.Level) bool` и `LogAttrs(context.Context, slog.Level, string, ...slog.Attr)`. Подключение может вызывать их параллельно. [Интерфейс Logger](../logging.go) · [Документация Go log/slog](https://pkg.go.dev/log/slog)
