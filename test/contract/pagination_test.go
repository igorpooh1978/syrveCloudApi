package contract_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	sdk "github.com/igorpooh1978/syrveCloudApi"
	"github.com/oapi-codegen/nullable"
)

func TestPaginationReferenceCoversAllTypedRoutes(t *testing.T) {
	index, err := os.ReadFile("../../docs/pagination-methods.md")
	if err != nil {
		t.Fatal(err)
	}
	pageRows := regexp.MustCompile("(?m)^\\| \\[\\x60([^\\x60]+)\\x60\\]\\([^)]+\\)[^|]*\\| \\[\\x60([^\\x60]+)\\x60\\]\\(([^)]+)\\) \\|").FindAllStringSubmatch(string(index), -1)
	documented := make(map[string]string, len(pageRows))
	for _, row := range pageRows {
		if _, ok := documented[row[1]]; ok {
			t.Fatalf("duplicate pagination row for %s", row[1])
		}
		file, anchor, ok := strings.Cut(row[3], "#")
		if !ok {
			t.Fatalf("pagination row has no method anchor: %s", row[3])
		}
		page, err := os.ReadFile("../../docs/" + file)
		if err != nil {
			t.Fatal(err)
		}
		start := "<a name=\"" + anchor + "\"></a>"
		_, section, ok := strings.Cut(string(page), start)
		section, _, _ = strings.Cut(section, "\n## ")
		if !ok || !strings.Contains(section, "conn."+row[2]+"(ctx,") {
			t.Fatalf("pagination link for %s does not lead to its Go example", row[1])
		}
		documented[row[1]] = row[2]
	}
	connType := reflect.TypeFor[*sdk.Connection]()
	for route, operation := range readOperationContract(t) {
		method, ok := connType.MethodByName(operation.Connection)
		if !ok || method.Type.NumIn() < 3 {
			continue
		}
		request := method.Type.In(2)
		if request.Kind() == reflect.Pointer {
			request = request.Elem()
		}
		if request.Kind() != reflect.Struct {
			continue
		}
		has := func(name string) bool { _, ok := request.FieldByName(name); return ok }
		paged := has("Limit") && has("Offset") ||
			has("PageSize") && (has("Page") || has("PageNumber") || has("Revision") && has("LastTransactionId"))
		if !paged {
			continue
		}
		name, ok := documented[route]
		if !ok {
			t.Errorf("missing pagination documentation for %s", route)
		}
		if _, ok := connType.MethodByName(name); !ok {
			t.Errorf("missing documented page iterator %q for %s", name, route)
		}
		delete(documented, route)
	}
	if len(documented) != 0 {
		t.Errorf("unexpected pagination routes in the index: %v", documented)
	}
}

func TestFinancePaginationTreatsCountAsPageSize(t *testing.T) {
	var offsets []int
	conn := paginationConnection(t, "/api/finance/v1/account/list", func(w http.ResponseWriter, r *http.Request) {
		var req sdk.FinanceV1AccountListRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Limit != 100 {
			t.Errorf("got page size %d, want SDK default 100", req.Limit)
		}
		offsets = append(offsets, req.Offset)
		if req.Offset >= 2 {
			sendJSON(w, http.StatusOK, "{\"accounts\":[],\"count\":0}")
			return
		}
		sendJSON(w, http.StatusOK, "{\"accounts\":[{}],\"count\":1}")
	})
	items, err := conn.ListAllFinanceAccountsV1(t.Context(), sdk.FinanceV1AccountListRequest{}, nil)
	if err != nil || len(items) != 2 || !slices.Equal(offsets, []int{0, 1, 2}) {
		t.Fatalf("got %d entries, offsets %v, error %v", len(items), offsets, err)
	}
}

func TestCounteragentMaximumUsesRouteLimit(t *testing.T) {
	var offsets []int
	conn := paginationConnection(t, "/api/inventory/v1/counteragents/list", func(w http.ResponseWriter, r *http.Request) {
		var body sdk.InventoryV1CounteragentsListRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Limit == nil || *body.Limit != 500 || body.Offset == nil {
			t.Fatalf("unexpected page request: %+v", body)
		}
		offsets = append(offsets, *body.Offset)
		if len(offsets) == 1 {
			w.Header().Set("Retry-After", "0")
			sendJSON(w, http.StatusTooManyRequests, "{\"error\":\"TOO_MANY_REQUESTS\"}")
			return
		}
		sendJSON(w, http.StatusOK, "{\"counteragents\":[{}],\"totalCount\":1}")
	})
	req := sdk.InventoryV1CounteragentsListRequest{Limit: new(501)}
	if _, err := conn.ListAllInventoryCounteragentsV1(t.Context(), req, nil); err == nil || len(offsets) != 0 {
		t.Fatalf("out-of-range page size got %d calls, error %v", len(offsets), err)
	}
	req.Limit = new(500)
	items, err := conn.ListAllInventoryCounteragentsV1(t.Context(), req, nil)
	if err != nil || len(items) != 1 || !slices.Equal(offsets, []int{0, 0}) {
		t.Fatalf("got %d entries, offsets %v, error %v", len(items), offsets, err)
	}
}

func TestSalaryPaginationRetriesTheSameOffset(t *testing.T) {
	var offsets []int
	conn := paginationConnection(t, "/api/employees/v1/salary/list", func(w http.ResponseWriter, r *http.Request) {
		var req sdk.EmployeesV1SalaryListRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Limit == nil || *req.Limit != 50 || req.Offset == nil {
			t.Fatalf("unexpected page request: %+v", req)
		}
		offsets = append(offsets, *req.Offset)
		if len(offsets) == 2 {
			w.Header().Set("Retry-After", "0")
			sendJSON(w, http.StatusTooManyRequests, `{"error":"TOO_MANY_REQUESTS"}`)
			return
		}
		sendJSON(w, http.StatusOK, `{"items":[{}],"totalCount":2}`)
	})
	items, err := conn.ListAllEmployeesSalariesV1(t.Context(), sdk.EmployeesV1SalaryListRequest{}, nil)
	if err != nil || len(items) != 2 || !slices.Equal(offsets, []int{0, 1, 1}) {
		t.Fatalf("got %d entries, offsets %v, error %v", len(items), offsets, err)
	}
}

func TestCountOnlyPaginationKeepsTotal(t *testing.T) {
	var calls int
	conn := paginationConnection(t, "/api/inventory/v1/stock-operations/calculate", func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req sdk.InventoryV1StockOperationsCalculateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Limit == nil || *req.Limit != 0 {
			t.Fatalf("count-only request was changed: %+v", req)
		}
		sendJSON(w, http.StatusOK, "{\"items\":[],\"totalCount\":12}")
	})
	req := sdk.InventoryV1StockOperationsCalculateRequest{Limit: new(0)}
	total := 0
	for page, err := range conn.IterCalculateInventoryStockOperationsV1Pages(t.Context(), req, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if page.TotalCount != nil {
			total = *page.TotalCount
		}
	}
	if calls != 1 || total != 12 {
		t.Fatalf("count-only result got %d calls and total %d", calls, total)
	}
}

func TestAssemblyChartPaginationPreservesCompanionData(t *testing.T) {
	var offsets []int
	conn := paginationConnection(t, "/api/nomenclature/v3/assembly-chart/list", func(w http.ResponseWriter, r *http.Request) {
		var req sdk.NomenclatureV3AssemblyChartListRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Offset == nil || req.KnownRevision == nil || *req.KnownRevision != 5 {
			t.Fatalf("the traversal changed the starting revision: %+v", req)
		}
		offsets = append(offsets, *req.Offset)
		if *req.Offset == 0 {
			sendJSON(w, http.StatusOK, "{\"items\":[{}],\"count\":2,\"knownRevision\":8}")
			return
		}
		sendJSON(w, http.StatusOK, "{\"items\":[],\"count\":2,\"deletedAssemblyChartIds\":[\"deleted-id\"],\"knownRevision\":8}")
	})
	req := sdk.NomenclatureV3AssemblyChartListRequest{Limit: new(1), KnownRevision: new(5)}
	var deleted []string
	var revision int
	for page, err := range conn.IterNomenclatureAssemblyChartsV3Pages(t.Context(), req, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if page.DeletedAssemblyChartIds != nil {
			deleted = append(deleted, (*page.DeletedAssemblyChartIds)...)
		}
		if page.KnownRevision != nil {
			revision = *page.KnownRevision
		}
	}
	if revision != 8 || !slices.Equal(deleted, []string{"deleted-id"}) || !slices.Equal(offsets, []int{0, 1}) {
		t.Fatalf("got revision %d, deleted IDs %v, offsets %v", revision, deleted, offsets)
	}
}

func TestDraftsPaginationReadsNullableOffset(t *testing.T) {
	var offsets []int32
	conn := paginationConnection(t, "/api/1/deliveries/drafts/by_filter", func(w http.ResponseWriter, r *http.Request) {
		var req sdk.V1DeliveriesDraftsByFilterRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		limit, limitErr := req.Limit.Get()
		offset, offsetErr := req.Offset.Get()
		if limit != 50 || limitErr != nil || offsetErr != nil {
			t.Fatalf("unexpected nullable page arguments: %d %v, %d %v", limit, limitErr, offset, offsetErr)
		}
		offsets = append(offsets, offset)
		if len(offsets) == 1 {
			sendJSON(w, http.StatusOK, "{\"drafts\":[{}]}")
		} else {
			sendJSON(w, http.StatusOK, "{\"drafts\":[]}")
		}
	})
	req := &sdk.V1DeliveriesDraftsByFilterRequest{Offset: nullable.NewNullableWithValue(int32(4))}
	for _, err := range conn.IterDeliveriesDraftsByFilterV1Pages(t.Context(), req, nil) {
		if err != nil {
			t.Fatal(err)
		}
	}
	original, err := req.Offset.Get()
	if err != nil || original != 4 || !slices.Equal(offsets, []int32{4, 5}) {
		t.Fatalf("offsets %v, original %d, error %v", offsets, original, err)
	}
}

func TestCouponPaginationRequiresAndAdvancesAnExplicitPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var numbers []int32
		var throttledAt time.Time
		conn := paginationConnection(t, "/api/1/loyalty/syrve/coupons/by_series", func(w http.ResponseWriter, r *http.Request) {
			var req sdk.V1LoyaltySyrveCouponsBySeriesRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if req.Page == nil || req.PageSize == nil || *req.PageSize != 20 {
				t.Fatalf("iterator changed the explicit page parameters: %+v", req)
			}
			numbers = append(numbers, *req.Page)
			switch len(numbers) {
			case 1:
				throttledAt = time.Now()
				sendJSON(w, http.StatusTooManyRequests, "{\"error\":\"TOO_MANY_REQUESTS\"}")
			case 2:
				if got := time.Since(throttledAt); got != 1*time.Second {
					t.Errorf("waited %s for the retry, want %d seconds", got, 1)
				}
				sendJSON(w, http.StatusOK, "{\"notActivatedCoupon\":[{}]}")
			default:
				sendJSON(w, http.StatusOK, "{\"notActivatedCoupon\":[]}")
			}
		})
		req := &sdk.V1LoyaltySyrveCouponsBySeriesRequest{PageSize: new(int32(20))}
		if _, err := conn.ListAllLoyaltySyrveCouponsBySeriesV1(t.Context(), req, nil); err == nil || len(numbers) != 0 {
			t.Fatalf("missing page got %d requests, error %v", len(numbers), err)
		}
		req.Page = new(int32(1))
		coupons, err := conn.ListAllLoyaltySyrveCouponsBySeriesV1(t.Context(), req, nil)
		if err != nil || len(coupons) != 1 || !slices.Equal(numbers, []int32{1, 1, 2}) {
			t.Fatalf("got %d coupons, page numbers %v, error %v", len(coupons), numbers, err)
		}
	})
}

func TestTransactionPaginationAdvancesBothCursorFields(t *testing.T) {
	const firstID = "00000000-0000-4000-8000-000000000033"
	const nextID = "00000000-0000-4000-8000-000000000034"
	for _, repeat := range []bool{false, true} {
		t.Run(fmt.Sprintf("repeat=%t", repeat), func(t *testing.T) {
			var ids []string
			conn := paginationConnection(t, "/api/1/loyalty/syrve/customer/transactions/by_revision", func(w http.ResponseWriter, r *http.Request) {
				var req sdk.V1LoyaltySyrveCustomerTransactionsByRevisionRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				id, err := req.LastTransactionId.Get()
				if err != nil || req.Revision == nil || *req.Revision != 5 {
					t.Fatalf("expected both cursor fields, got %+v and %v", req, err)
				}
				ids = append(ids, id.String())
				if repeat {
					sendJSON(w, http.StatusOK, fmt.Sprintf("{\"transactions\":[{}],\"lastRevision\":5,\"lastTransactionId\":%q}", firstID))
				} else if len(ids) == 1 {
					sendJSON(w, http.StatusOK, fmt.Sprintf("{\"transactions\":[{}],\"lastRevision\":5,\"lastTransactionId\":%q}", nextID))
				} else {
					sendJSON(w, http.StatusOK, "{\"transactions\":[]}")
				}
			})
			startID, err := uuid.Parse(firstID)
			if err != nil {
				t.Fatal(err)
			}
			req := &sdk.V1LoyaltySyrveCustomerTransactionsByRevisionRequest{
				PageSize: 10, Revision: new(int64(5)), LastTransactionId: nullable.NewNullableWithValue(startID),
			}
			var received int
			var sawCursorError bool
			for page, err := range conn.IterLoyaltySyrveCustomerTransactionsByRevisionV1Pages(t.Context(), req, nil) {
				if err != nil {
					if !repeat || !strings.Contains(err.Error(), "cursor did not advance") {
						t.Fatal(err)
					}
					sawCursorError = true
					break
				}
				received++
				if page.Transactions != nil && len(*page.Transactions) > 0 {
					*page.LastRevision = 42
				}
			}
			if repeat {
				if !sawCursorError || received != 1 || !slices.Equal(ids, []string{firstID}) {
					t.Fatalf("got %d responses and cursor IDs %v", received, ids)
				}
			} else if received != 2 || !slices.Equal(ids, []string{firstID, nextID}) {
				t.Fatalf("got %d responses and cursor IDs %v", received, ids)
			}
		})
	}
}
