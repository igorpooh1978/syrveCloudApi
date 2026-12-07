package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/igorpooh1978/syrveCloudApi"
)

type catalogTransport http.HandlerFunc

func (transport catalogTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	recorder := httptest.NewRecorder()
	transport(recorder, req)
	return recorder.Result(), nil
}

func catalogConnection(t *testing.T, handler http.HandlerFunc) *sdk.Connection {
	t.Helper()
	return paginationConnection(t, "/api/nomenclature/v2/product/list", handler)
}

func paginationConnection(t *testing.T, path string, handler http.HandlerFunc) *sdk.Connection {
	t.Helper()
	conn, err := sdk.Connect(t.Context(), sdk.Config{
		AppID: appID, ClientSecret: "example-secret", APIKey: "example-key",
		Transport: catalogTransport(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/access_token":
				sendToken(w, "example-token")
			case path:
				if r.Header.Get("Authorization") != "Bearer example-token" {
					t.Error("paginated request did not carry the session token")
				}
				handler(w, r)
			default:
				t.Errorf("unexpected path %s", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func catalogRequest(t *testing.T, req *http.Request) sdk.NomenclatureV2ProductListRequest {
	t.Helper()
	var body sdk.NomenclatureV2ProductListRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Limit == nil || body.Offset == nil {
		t.Fatal("catalog request omitted limit or offset")
	}
	return body
}

func TestCatalogIteratorRetriesSameOffsetAfterRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header func() string
		delay  time.Duration
	}{
		{name: "seconds", header: func() string { return "2" }, delay: 2 * time.Second},
		{name: "HTTP date", header: func() string { return time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat) }, delay: 3 * time.Second},
		{name: "invalid header", header: func() string { return "invalid" }, delay: time.Second},
		{name: "missing header", header: func() string { return "" }, delay: time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var offsets []int
				var rateLimitedAt time.Time
				conn := catalogConnection(t, func(w http.ResponseWriter, r *http.Request) {
					req := catalogRequest(t, r)
					offsets = append(offsets, *req.Offset)
					if *req.Limit != 2 || req.Filters == nil || len(*req.Filters) != 0 || r.Header.Get("Timeout") != "7" {
						t.Errorf("filter, limit, or timeout changed across pages")
					}
					switch len(offsets) {
					case 1:
						sendJSON(w, http.StatusOK, "{\"items\":[{\"name\":\"fourth\"}],\"totalCount\":5}")
					case 2:
						rateLimitedAt = time.Now()
						if header := tc.header(); header != "" {
							w.Header().Set("Retry-After", header)
						}
						sendJSON(w, http.StatusTooManyRequests, "{\"error\":\"TOO_MANY_REQUESTS\"}")
					case 3:
						if elapsed := time.Since(rateLimitedAt); elapsed != tc.delay {
							t.Errorf("retry waited %s, want %s", elapsed, tc.delay)
						}
						sendJSON(w, http.StatusOK, "{\"items\":[{\"name\":\"fifth\"}],\"totalCount\":5}")
					default:
						t.Error("unexpected extra page")
						w.WriteHeader(http.StatusNotFound)
					}
				})
				req := sdk.NomenclatureV2ProductListRequest{
					Limit: new(2), Offset: new(3), Filters: new([]sdk.NomenclatureProductV2Filter{}),
				}
				products, err := conn.ListAllNomenclatureProductsV2(t.Context(), req, new(7))
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(offsets, []int{3, 4, 4}) || *req.Offset != 3 || *req.Limit != 2 {
					t.Fatalf("got offsets %v, caller limit=%d offset=%d", offsets, *req.Limit, *req.Offset)
				}
				if len(products) != 2 || products[0].Name == nil || *products[0].Name != "fourth" ||
					products[1].Name == nil || *products[1].Name != "fifth" {
					t.Fatalf("unexpected products instead of two distinct records: %v", products)
				}
			})
		})
	}
}

func TestCatalogIteratorStopsWithoutPrefetching(t *testing.T) {
	var offsets []int
	conn := catalogConnection(t, func(w http.ResponseWriter, r *http.Request) {
		req := catalogRequest(t, r)
		offsets = append(offsets, *req.Offset)
		if *req.Limit != 100 || r.Header.Get("Timeout") != "15" {
			t.Error("unexpected default page size or server timeout")
		}
		if *req.Offset == 0 {
			sendJSON(w, http.StatusOK, "{\"items\":[{},{}]}")
		} else {
			sendJSON(w, http.StatusOK, "{\"items\":[]}")
		}
	})

	seq := conn.IterNomenclatureProductsV2(t.Context(), sdk.NomenclatureV2ProductListRequest{}, nil)
	if len(offsets) != 0 {
		t.Fatal("creating the iterator sent a request")
	}
	for _, err := range seq {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if !slices.Equal(offsets, []int{0}) {
		t.Fatalf("requests after early stop: %v", offsets)
	}
	var count int
	for _, err := range seq {
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 2 || !slices.Equal(offsets, []int{0, 0, 2}) {
		t.Fatalf("got %d products and offsets %v", count, offsets)
	}
}

func TestCatalogIteratorStopsOnContextDeadlineDuringRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls int
		conn := catalogConnection(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Retry-After", "90")
			sendJSON(w, http.StatusTooManyRequests, "{\"error\":\"TOO_MANY_REQUESTS\"}")
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		start := time.Now()
		products, err := conn.ListAllNomenclatureProductsV2(ctx, sdk.NomenclatureV2ProductListRequest{}, nil)
		if !errors.Is(err, context.DeadlineExceeded) || products != nil || calls != 1 || time.Since(start) != time.Second {
			t.Fatalf("got %d products, %d calls after %s, error %v", len(products), calls, time.Since(start), err)
		}
	})
}

func TestCatalogIteratorReturnsErrorsWithoutAnUnboundedRetry(t *testing.T) {
	for _, tc := range []struct {
		status int
		calls  int
		delay  time.Duration
	}{
		{status: http.StatusTooManyRequests, calls: 4, delay: 7 * time.Second},
		{status: http.StatusInternalServerError, calls: 1},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var offsets []int
				conn := catalogConnection(t, func(w http.ResponseWriter, r *http.Request) {
					req := catalogRequest(t, r)
					offsets = append(offsets, *req.Offset)
					if len(offsets) == 1 {
						sendJSON(w, http.StatusOK, "{\"items\":[{}],\"totalCount\":2}")
						return
					}
					sendJSON(w, tc.status, "{\"error\":\"CATALOG_FAILURE\"}")
				})
				start := time.Now()
				products, err := conn.ListAllNomenclatureProductsV2(t.Context(), sdk.NomenclatureV2ProductListRequest{}, nil)
				var apiErr *sdk.APIError
				if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status || products != nil ||
					len(offsets) != tc.calls+1 || offsets[0] != 0 || time.Since(start) != tc.delay {
					t.Fatalf("got %d products, offsets %v after %s, error %v", len(products), offsets, time.Since(start), err)
				}
				for _, offset := range offsets[1:] {
					if offset != 1 {
						t.Fatalf("failed page was retried with a different offset: %v", offsets)
					}
				}
			})
		})
	}
}

func TestCatalogIteratorRejectsInvalidPageParameters(t *testing.T) {
	conn := catalogConnection(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid pagination sent a request")
	})
	for _, req := range []sdk.NomenclatureV2ProductListRequest{
		{Limit: new(0)},
		{Limit: new(1001)},
		{Offset: new(-1)},
	} {
		if products, err := conn.ListAllNomenclatureProductsV2(t.Context(), req, nil); err == nil || products != nil {
			t.Fatalf("expected a pagination error, got %d products, error %v", len(products), err)
		}
	}
}
