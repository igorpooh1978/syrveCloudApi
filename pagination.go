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

	"github.com/oapi-codegen/nullable"
)

const maxPageRetries = 3

type numberedPageConfig struct {
	limit, position      *int
	defaultLimit         int
	minLimit, maxLimit   int
	maxPosition          int
	singlePageAtZero     bool
	singlePageAtNegative bool
	requirePosition      bool
	byPageNumber         bool
	retryBase            time.Duration
}

func (cfg numberedPageConfig) start() (limit, position int, singlePage bool, err error) {
	limit = cfg.defaultLimit
	if cfg.limit != nil {
		limit = *cfg.limit
		singlePage = (limit == 0 && cfg.singlePageAtZero) || (limit < 0 && cfg.singlePageAtNegative)
	}
	if !singlePage && (limit < max(1, cfg.minLimit) || cfg.maxLimit > 0 && limit > cfg.maxLimit) {
		if cfg.maxLimit > 0 {
			err = fmt.Errorf("syrvecloud: page size must be between %d and %d, got %d", max(1, cfg.minLimit), cfg.maxLimit, limit)
		} else {
			err = fmt.Errorf("syrvecloud: page size must be at least %d, got %d", max(1, cfg.minLimit), limit)
		}
		return
	}
	if cfg.position == nil {
		if cfg.requirePosition {
			err = errors.New("syrvecloud: an explicit starting page number is required")
		}
		return
	}
	position = *cfg.position
	if position < 0 || cfg.maxPosition > 0 && position > cfg.maxPosition {
		err = fmt.Errorf("syrvecloud: invalid starting offset or page number %d", position)
	}
	return
}

func numberedPages[P any](
	ctx context.Context,
	cfg numberedPageConfig,
	fetch func(limit, position int) (P, error),
	size func(P) (rows int, total *int),
) iter.Seq2[P, error] {
	return func(yield func(P, error) bool) {
		limit, position, singlePage, err := cfg.start()
		if err != nil {
			var zero P
			yield(zero, err)
			return
		}
		maxPosition := cfg.maxPosition
		if maxPosition == 0 {
			maxPosition = math.MaxInt
		}
		get := func(position int) (P, error) { return fetch(limit, position) }
		next := func(position int, page P) (int, bool, error) {
			rows, total := size(page)
			if singlePage || rows == 0 {
				return position, false, nil
			}
			if !cfg.byPageNumber && total != nil && (*total <= position || rows >= *total-position) {
				return position, false, nil
			}
			step := rows
			if cfg.byPageNumber {
				step = 1
			}
			if step > maxPosition-position {
				return position, false, errors.New("syrvecloud: next offset or page number exceeds the supported integer range")
			}
			return position + step, true, nil
		}
		paginate(ctx, position, cfg.retryBase, get, next)(yield)
	}
}

type transactionCursor struct {
	revision *int64
	id       nullable.Nullable[UUID]
}

func transactionPages[P any](
	ctx context.Context,
	limit int,
	start transactionCursor,
	fetch func(transactionCursor) (P, error),
	readCursor func(P) (int, transactionCursor),
) iter.Seq2[P, error] {
	return func(yield func(P, error) bool) {
		var zero P
		if limit <= 0 {
			yield(zero, fmt.Errorf("syrvecloud: page size must be positive, got %d", limit))
			return
		}
		if _, err := start.id.Get(); err == nil && start.revision == nil {
			yield(zero, errors.New("syrvecloud: a transaction cursor ID requires a revision"))
			return
		}
		next := func(current transactionCursor, page P) (transactionCursor, bool, error) {
			rows, cursor := readCursor(page)
			if rows == 0 {
				return current, false, nil
			}
			id, idErr := cursor.id.Get()
			if cursor.revision == nil || idErr != nil {
				return current, false, errors.New("syrvecloud: transaction page did not return a continuation revision and ID")
			}
			if current.revision != nil {
				previousID, previousIDErr := current.id.Get()
				if *cursor.revision < *current.revision ||
					(*cursor.revision == *current.revision && previousIDErr == nil && id == previousID) {
					return current, false, errors.New("syrvecloud: transaction cursor did not advance")
				}
			}
			return transactionCursor{revision: new(*cursor.revision), id: nullable.NewNullableWithValue(id)}, true, nil
		}
		paginate(ctx, start, 0, fetch, next)(yield)
	}
}

func paginate[C, P any](
	ctx context.Context,
	start C,
	retryBase time.Duration,
	fetch func(C) (P, error),
	next func(C, P) (C, bool, error),
) iter.Seq2[P, error] {
	return func(yield func(P, error) bool) {
		var zero P
		cursor := start
		for {
			page, err := fetchPageWithRetry(ctx, cursor, retryBase, fetch)
			if err != nil {
				yield(zero, err)
				return
			}
			nextCursor, more, err := next(cursor, page)
			if !yield(page, nil) {
				return
			}
			cursor = nextCursor
			if err != nil {
				yield(zero, err)
				return
			}
			if !more {
				return
			}
		}
	}
}

func fetchPageWithRetry[C, P any](
	ctx context.Context,
	cursor C,
	retryBase time.Duration,
	fetch func(C) (P, error),
) (P, error) {
	if retryBase == 0 {
		retryBase = time.Second
	}
	for retry := 0; ; retry++ {
		if err := ctx.Err(); err != nil {
			var zero P
			return zero, err
		}
		page, err := fetch(cursor)
		var apiErr *APIError
		if retry == maxPageRetries || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests {
			return page, err
		}

		timer := time.NewTimer(retryDelay(apiErr.RetryAfter, retryBase<<retry))
		select {
		case <-ctx.Done():
			timer.Stop()
			var zero P
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
}

func retryDelay(header string, fallback time.Duration) time.Duration {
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

func int32PageValue(value *int32) *int {
	if value == nil {
		return nil
	}
	return new(int(*value))
}

func nullablePageValue(value nullable.Nullable[int32]) *int {
	n, err := value.Get()
	if err != nil {
		return nil
	}
	return new(int(n))
}

func defaultPageValue(value int) *int {
	if value == 0 {
		return nil
	}
	return &value
}

func pageItems[T any](items *[]T) []T {
	if items == nil {
		return nil
	}
	return *items
}

func collectPageItems[P, T any](ctx context.Context, pages iter.Seq2[P, error], items func(P) []T) ([]T, error) {
	var result []T
	for page, err := range pages {
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result = append(result, items(page)...)
	}
	return result, nil
}
