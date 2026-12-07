package syrvecloud

import (
	"context"
	"iter"
)

// IterNomenclatureProductsV2 reads the v2 product catalog one page at a time.
// It preserves request filters and starts at request.Offset, or zero when it is nil.
// A nil request.Limit uses 100 products per page. Valid limits are 1 through 1000.
// A nil timeoutSeconds uses the operation's default timeout of 15 seconds.
//
// The iterator retries the current page up to three times on HTTP 429. It waits
// for Retry-After when valid, or backs off for 1, 2, then 4 seconds. The context
// bounds the entire traversal, including retry waits. Iteration stops on the first
// error after yielding it once. Breaking the range stops further requests.
func (c *Connection) IterNomenclatureProductsV2(
	ctx context.Context,
	request NomenclatureV2ProductListRequest,
	timeoutSeconds *int,
) iter.Seq2[NomenclatureProductResponse, error] {
	return func(yield func(NomenclatureProductResponse, error) bool) {
		for page, err := range c.IterNomenclatureProductsV2Pages(ctx, request, timeoutSeconds) {
			if err != nil {
				yield(NomenclatureProductResponse{}, err)
				return
			}
			for _, product := range pageItems(page.Items) {
				if err := ctx.Err(); err != nil {
					yield(NomenclatureProductResponse{}, err)
					return
				}
				if !yield(product, nil) {
					return
				}
			}
		}
	}
}

// ListAllNomenclatureProductsV2 collects the catalog from request.Offset onward
// using IterNomenclatureProductsV2. It returns a nil slice and the error if any
// page fails. Use the iterator to process products as they arrive.
func (c *Connection) ListAllNomenclatureProductsV2(
	ctx context.Context,
	request NomenclatureV2ProductListRequest,
	timeoutSeconds *int,
) ([]NomenclatureProductResponse, error) {
	var products []NomenclatureProductResponse
	for product, err := range c.IterNomenclatureProductsV2(ctx, request, timeoutSeconds) {
		if err != nil {
			return nil, err
		}
		products = append(products, product)
	}
	return products, nil
}
