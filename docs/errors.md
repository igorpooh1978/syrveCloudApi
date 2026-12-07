# HTTP responses and SDK errors

## Handling results

Check `err` before using the success result of a typed call. A failed operation returns the zero value for its success type, such as a nil response pointer, and the error. A non-2xx HTTP response becomes `*syrvecloud.APIError`. A transport or context failure has no HTTP response. A success with an invalid JSON body or an unexpected status can return a decoding or response error.

~~~go
result, err := conn.ListNomenclatureProductsV2(ctx,
    syrvecloud.NomenclatureV2ProductListRequest{Limit: new(100)}, nil,
)
if err != nil {
    var apiErr *syrvecloud.APIError
    if errors.As(err, &apiErr) {
        log.Printf("Syrve %s %s: HTTP %d, code=%s, correlationId=%s",
            apiErr.Method, apiErr.Path, apiErr.StatusCode, apiErr.Code, apiErr.CorrelationID)
    }
    return err
}
if result.Items != nil {
    fmt.Println(len(*result.Items))
}
~~~

Import `errors`, `fmt`, `log`, and `github.com/igorpooh1978/syrveCloudApi` for this example.

An HTTP 200 can signal that Syrve accepted an asynchronous command. Check the returned `creationStatus` and use the command's `correlationId` to look up its outcome. An outcome of `Error` can appear in the body of an HTTP 200. [Creating an order](reference/orders.md#createorderv1) · [Checking a command](reference/operations.md#getcommandstatusv1)

## APIError fields

| Field | Meaning |
| --- | --- |
| `Method`, `Path` | HTTP operation |
| `StatusCode` | HTTP status from Syrve or an intermediary |
| `CorrelationID` | Request identifier reported by the service |
| `Code` | Most specific error code the SDK could extract |
| `ErrorCode` | Value of the explicit `errorCode` field, when present |
| `Message` | Service's explanation, when available |
| `Details` | Structured error details when the response provides them |
| `RetryAfter` | Raw Retry-After header, which may contain seconds or an HTTP date |

An error body might contain `{"error":"INVALID_REQUEST","errorDescription":"Missing required field"}` or include fields such as `code`, `errorCode`, and `message`. The SDK preserves status and available diagnostic headers even when the response body is empty, HTML, or invalid JSON. `err.Error()` contains the route and status. Treat diagnostic fields as application data when logging them.

## HTTP statuses

### HTTP 400

Syrve rejected the request format, parameters, or content. Review the operation's required fields and the reported error details.

### HTTP 401

The Bearer token is missing, invalid, expired, or denied. A protected typed request is retried once after token refresh. A second 401 is returned to the caller. If the exchange itself returns 401, check the application credentials, API key, and permissions. [Token exchange](reference/authorization.md#refreshaccesstoken) · [TokenStore](token-store.md)

### HTTP 402

Syrve reports restricted access. Check the error details, key, and license. The SDK returns the response as an APIError.

### HTTP 403

The current key cannot perform the operation or access the requested organization. Check organization scope and the route-specific conditions.

### HTTP 404

A resource could not be found. Verify its ID, organization, and the method's response description.

### HTTP 405

The route does not accept the HTTP method used. Confirm the method and path in OpenAPI.

### HTTP 408

The HTTP service timed out while processing the request. This is separate from local context cancellation. Confirm the outcome of a state-changing request before retrying it.

### HTTP 409

The request conflicts with existing data or resource state. Examples include trying to edit a document outside draft status or creating a duplicate counterparty. [Inventory documents](reference/inventory-disassembledocument.md#updateinventorydisassembledocumentv1) · [Counterparties](reference/inventory-counteragents.md#createinventorycounteragentsv1)

### HTTP 410

In [GetCommandStatusV1](reference/operations.md#getcommandstatusv1), the command ID is unknown or its status is no longer retained. Use the ID from the original command and the same organization.

### HTTP 422

Syrve could parse the request but could not process its data. Consult the response details. Some read operations can exceed a supported volume.

### HTTP 423

Syrve reports a locked key or resource. Check the error details and current record or organization state.

### HTTP 429

[Page iterators](pagination-methods.md) retry the current page according to `Retry-After`. Direct SDK methods return the error to the caller.

A rate limit was exceeded. Reduce request frequency and honor `RetryAfter` when present.

### HTTP 500

Syrve reported an internal error. Use the operation and correlation ID to investigate.

### HTTP 502

A gateway or upstream service failed. Some operations describe this as an RMS failure.

### HTTP 503

The service is temporarily unavailable.

### HTTP 504

The gateway timed out waiting for an upstream service. For a state-changing operation, verify the outcome before resubmitting.

### Application error codes

Inspect `APIError.Code` and the rest of the response alongside the HTTP status. A route may use the same HTTP status for multiple business conditions. [Operation index](operations.md) · [Syrve Cloud API](https://api-eu.syrve.live/docs)
