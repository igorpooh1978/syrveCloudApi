# Pagination and rate limits

## Reading the product catalog

Use `limit` from 1 to 1000 and a zero-based `offset` with [`ListNomenclatureProductsV2`](reference/nomenclature-nomenclatureproduct.md#listnomenclatureproductsv2). `items` holds the current page and `totalCount` counts records matching the filters. Check each method's request table for its limits. Some methods assign special behavior to `0`. [Syrve Cloud EU OpenAPI](https://api-eu.syrve.live/api-docs/docs)

The example reads 100 records per request. Start with `offset = 0`. On error, the function returns the offset at which to resume. Keep the same filters for every page and advance `offset` by the number of records received. When no total is available, the loop stops on an empty page. Import `context` and `github.com/igorpooh1978/syrveCloudApi`.

~~~go
func readProducts(
    ctx context.Context,
    conn *syrvecloud.Connection,
    request syrvecloud.NomenclatureV2ProductListRequest,
    offset int,
    consume func([]syrvecloud.NomenclatureProductResponse) error,
) (int, error) {
    request.Limit = new(100)
    for {
        request.Offset = &offset
        page, err := conn.ListNomenclatureProductsV2(ctx, request, nil)
        if err != nil {
            return offset, err
        }
        if page.Items == nil || len(*page.Items) == 0 {
            return offset, nil
        }
        if err := consume(*page.Items); err != nil {
            return offset, err
        }
        offset += len(*page.Items)
        if page.TotalCount != nil && offset >= *page.TotalCount {
            return offset, nil
        }
    }
}
~~~

## HTTP 429

A request with a valid page size can still receive `429 Too Many Requests`. The SDK returns an [`*APIError`](errors.md#http-429) and preserves the `Retry-After` header when present. The application can resume with the same `offset` after the delay. Configure request pacing for your Syrve integration. The OpenAPI operation documents the status without specifying a numeric request quota. [Syrve Cloud API](https://api-eu.syrve.live/docs)
