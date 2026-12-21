---
name: syrve-cloud-sdk
description: Find and call documented Syrve Cloud HTTP operations with the Go SDK, persist tokens across restarts with a TokenStore, troubleshoot authentication and API errors, or update the generated contract.
---

# Syrve Cloud Go SDK

1. Find the route in [the operation index](../../../docs/operations.md). Follow its link to the operation page. Use its Connection method and check the meaning of request and response fields, required and nullable values, example bodies and documented responses. Follow the links for nested models. Use the generated wire method for the HTTP response envelope or an explicit [RMS protocol version header](../../../docs/client.md#rms-protocol-version).
2. Use [the connection guide](../../../docs/client.md) and [the organizations example](../../../examples/organizations/main.go) for authentication and token isolation. Use one connection per API key. Keep credentials and token values out of logs and examples.
3. For tokens that must survive a process restart, wire the application's cache through `Config.TokenStore` using the [Redis or Memcached example](../../../docs/token-store.md). Key by the entire `TokenScope`, save the value and `ExpiresAt` with a TTL, and return a zero token on a cache miss. `Connect` loads a reusable token. `Connection` saves its replacement and retries the typed request once after a `401`. Handle store errors and keep tokens out of logs.
4. Check the returned error before using a success result. For HTTP failures, consult the method-specific status and [the error guide](../../../docs/errors.md), then inspect `APIError.StatusCode`, `Code`, `CorrelationID` and `RetryAfter`. Read the route's behavior before retrying a business mutation.
5. Start bulk reads in the [pagination limits reference](../../../docs/pagination-methods.md). Follow the route link for its iterator or full-list method, maximum page size, continuation rules, and HTTP 429 behavior.
6. For missing or changed operations, run `python tools/openapi.py check`, consult the official OpenAPI, and follow [the maintenance guide](../../../docs/maintenance.md) to regenerate and verify.
