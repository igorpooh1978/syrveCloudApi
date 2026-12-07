# Pagination and rate limits

## Reading the product catalog

Use `ListAllNomenclatureProductsV2` to collect all catalog products matching the request filters. The SDK reads the pages in order and returns a slice.

~~~go
products, err := conn.ListAllNomenclatureProductsV2(
    ctx, syrvecloud.NomenclatureV2ProductListRequest{}, nil,
)
if err != nil {
    return err
}
fmt.Println(len(products))
~~~

For large catalogs, use `IterNomenclatureProductsV2` to process one product at a time. Breaking the loop stops it from fetching another page.

~~~go
request := syrvecloud.NomenclatureV2ProductListRequest{Limit: new(250)}
for product, err := range conn.IterNomenclatureProductsV2(ctx, request, nil) {
    if err != nil {
        return err
    }
    if err := process(product); err != nil {
        return err
    }
}
~~~

In this example, `process` is an application function that takes a `syrvecloud.NomenclatureProductResponse` and returns an `error`.

| Parameter | Behavior |
| --- | --- |
| `request.Limit` | Page size from 1 to 1000. Nil uses 100 |
| `request.Offset` | Starting position. Nil starts at 0 |
| `request.Filters` | The same filters apply to every page |
| `timeoutSeconds` | API processing timeout per request. Nil uses 15 seconds |
| `ctx` | Bounds the entire traversal, including retry waits |

The offset increases by the number of products received. The iterator stops at `totalCount` or on an empty page. If a later page fails, the iterator yields the error after any products it has already yielded. `ListAllNomenclatureProductsV2` returns a nil slice and the error. To request a single page, call [`ListNomenclatureProductsV2`](reference/nomenclature-nomenclatureproduct.md#listnomenclatureproductsv2). Check the reference for pagination rules on other endpoints. [Syrve Cloud EU OpenAPI](https://api-eu.syrve.live/api-docs/docs)

## Other paginated operations

The [pagination limits reference](pagination-methods.md) lists each route's maximum page size, defaults, continuation fields, and response array. Follow the route link for examples and stopping conditions. Use the full page iterator when the response has auxiliary arrays or cursor metadata.

The example reads product groups with a page size of 250. Select filters and a page size appropriate to the route.

~~~go
request := syrvecloud.NomenclatureV2GroupListRequest{Limit: 250}
for page, err := range conn.IterNomenclatureGroupsV2Pages(ctx, request, nil) {
    if err != nil {
        return err
    }
    if page.Groups != nil {
        fmt.Println(len(*page.Groups))
    }
}
~~~

A page iterator yields complete successful responses, including an empty terminal page when the service returns one. Available `ListAll…` methods collect records from a single response array and return a nil slice if traversal fails. For large results, process pages as they arrive.

## HTTP 429

After a 429, the iterator retries the same position or cursor up to three times per page. It accepts both the delay in seconds and the HTTP-date form of `Retry-After`. If the header is missing or invalid, the waits are 1, 2, and 4 seconds. When the retry budget is exhausted, the SDK returns the last [`APIError`](errors.md#http-429). Context cancellation or a deadline interrupts the wait.

Coordinate concurrent catalog reads that use the same credentials. The Syrve Cloud operation documents HTTP 429 without specifying a numeric request quota. [Syrve Cloud API](https://api-eu.syrve.live/docs)
