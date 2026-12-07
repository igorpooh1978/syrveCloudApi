package syrvecloud

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultCatalogPageSize = 100
	maxCatalogPageSize     = 1000
	maxCatalogPageRetries  = 3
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
	limit := defaultCatalogPageSize
	if request.Limit != nil {
		limit = *request.Limit
	}
	startOffset := 0
	if request.Offset != nil {
		startOffset = *request.Offset
	}

	return func(yield func(NomenclatureProductResponse, error) bool) {
		if limit < 1 || limit > maxCatalogPageSize {
			yield(NomenclatureProductResponse{}, fmt.Errorf("syrvecloud: product catalog limit must be between 1 and %d, got %d", maxCatalogPageSize, limit))
			return
		}
		if startOffset < 0 {
			yield(NomenclatureProductResponse{}, fmt.Errorf("syrvecloud: product catalog offset must be non-negative, got %d", startOffset))
			return
		}

		offset := startOffset
		pageRequest := request
		pageRequest.Limit = &limit
		pageRequest.Offset = &offset
		for {
			page, err := c.listNomenclatureProductPage(ctx, pageRequest, timeoutSeconds)
			if err != nil {
				yield(NomenclatureProductResponse{}, err)
				return
			}
			if page.Items == nil || len(*page.Items) == 0 {
				return
			}
			for _, product := range *page.Items {
				if err := ctx.Err(); err != nil {
					yield(NomenclatureProductResponse{}, err)
					return
				}
				if !yield(product, nil) {
					return
				}
			}

			count := len(*page.Items)
			if count > math.MaxInt-offset {
				yield(NomenclatureProductResponse{}, errors.New("syrvecloud: product catalog offset exceeds the supported integer range"))
				return
			}
			offset += count
			if page.TotalCount != nil && offset >= *page.TotalCount {
				return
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

func (c *Connection) listNomenclatureProductPage(
	ctx context.Context,
	request NomenclatureV2ProductListRequest,
	timeoutSeconds *int,
) (*NomenclatureProductListResponse, error) {
	for retry := 0; ; retry++ {
		page, err := c.ListNomenclatureProductsV2(ctx, request, timeoutSeconds)
		var apiErr *APIError
		if retry == maxCatalogPageRetries || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests {
			return page, err
		}

		timer := time.NewTimer(catalogRetryDelay(apiErr.RetryAfter, time.Second<<retry))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func catalogRetryDelay(header string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(header)
	seconds, err := strconv.ParseUint(value, 10, 64)
	if errors.Is(err, strconv.ErrRange) || (err == nil && seconds > uint64(math.MaxInt64/time.Second)) {
		return time.Duration(math.MaxInt64)
	}
	if err == nil {
		return time.Duration(seconds) * time.Second
	}
	if retryAt, err := http.ParseTime(value); err == nil {
		return max(0, time.Until(retryAt))
	}
	return fallback
}
