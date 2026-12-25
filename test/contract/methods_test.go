package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	syrve "github.com/igorpooh1978/syrveCloudApi"
)

// Both signatures must remain assignable to the same SDK method.
var (
	_ func(*syrve.Connection, context.Context, *syrve.V1CitiesRequest, *int) (*syrve.ContractsAddressCitiesResponse, error)                               = (*syrve.Connection).GetCitiesV1
	_ func(*syrve.Connection, context.Context, *syrve.V1CitiesJSONRequestBody, *int) (*syrve.IikoTransportPublicApiContractsAddressCitiesResponse, error) = (*syrve.Connection).GetCitiesV1
	_ *syrve.ContractsAddressCity                                                                                                                         = (*syrve.IikoTransportPublicApiContractsAddressCity)(nil)
)

type documentedOperation struct {
	Connection string
	Responses  []string
}

func readOperationContract(t *testing.T) map[string]documentedOperation {
	t.Helper()
	data, err := os.ReadFile("../../docs/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Operations map[string]documentedOperation
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	if len(contract.Operations) == 0 {
		t.Fatal("empty operation catalog")
	}
	for route, operation := range contract.Operations {
		if operation.Connection == "" || len(operation.Responses) == 0 {
			t.Fatalf("incomplete operation contract for %s", route)
		}
	}
	return contract.Operations
}

func TestAllConnectionMethodsDispatchDocumentedRoutes(t *testing.T) {
	operations := readOperationContract(t)
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			if r.Method != http.MethodPost || r.URL.Path != "/api/v2/access_token" {
				t.Errorf("first call was %s %s", r.Method, r.URL.Path)
			}
			sendToken(w, "test-token")
			return
		}
		wantAuthorization := "Bearer test-token"
		if r.URL.Path == "/api/v2/access_token" || r.URL.Path == "/api/1/access_token" {
			wantAuthorization = ""
		}
		if r.Header.Get("Authorization") != wantAuthorization {
			t.Errorf("unexpected Authorization for %s", r.URL.Path)
		}
		sendJSON(w, http.StatusBadRequest, `{"error":"TEST_ROUTE"}`)
	}))
	defer server.Close()
	conn, err := syrve.Connect(t.Context(), testConfig(server, "key"))
	if err != nil {
		t.Fatal(err)
	}
	routes := make([]string, 0, len(operations))
	for route := range operations {
		routes = append(routes, route)
	}
	slices.Sort(routes)
	for _, route := range routes {
		name := operations[route].Connection
		t.Run(name, func(t *testing.T) {
			method := reflect.ValueOf(conn).MethodByName(name)
			if !method.IsValid() {
				t.Fatal("Connection method is missing")
			}
			args := []reflect.Value{reflect.ValueOf(t.Context())}
			for index := 1; index < method.Type().NumIn(); index++ {
				args = append(args, reflect.Zero(method.Type().In(index)))
			}
			out := method.Call(args)
			err, _ := out[len(out)-1].Interface().(error)
			var apiErr *syrve.APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 ||
				apiErr.Method+" "+apiErr.Path != route || apiErr.Code != "TEST_ROUTE" {
				t.Fatalf("expected typed HTTP 400 from %s, got %v", route, err)
			}
		})
	}
	if calls.Load() != int32(len(operations)+1) {
		t.Fatalf("got %d calls for %d operations plus initial authentication", calls.Load(), len(operations))
	}
}

func TestOperationReferenceCoversContract(t *testing.T) {
	operations := readOperationContract(t)
	index, err := os.ReadFile("../../docs/operations.md")
	if err != nil {
		t.Fatal(err)
	}
	groupLink := regexp.MustCompile(`\]\(reference/([a-z0-9-]+\.md)#operation-table\)`)
	rowPattern := regexp.MustCompile("(?m)^\\| <a name=\"index-([a-z0-9]+)\"></a> `([^\n`]+)` \\| \\[`([A-Za-z0-9]+)`\\]\\(#([a-z0-9]+)\\)")
	type indexRow struct {
		page, source, route, name, anchor, rowAnchor string
	}
	var rows []indexRow
	pages := make(map[string]string)
	for _, link := range groupLink.FindAllStringSubmatch(string(index), -1) {
		filename := link[1]
		data, err := os.ReadFile(filepath.Join("../../docs/reference", filename))
		if err != nil {
			t.Fatal(err)
		}
		page := string(data)
		pages[filename] = page
		matches := rowPattern.FindAllStringSubmatchIndex(page, -1)
		if len(matches) == 0 {
			t.Errorf("%s has no linked operation table", filename)
		}
		for _, match := range matches {
			rest, _, _ := strings.Cut(page[match[1]:], "\n")
			rows = append(rows, indexRow{
				page: filename, source: rest, rowAnchor: page[match[2]:match[3]],
				route: page[match[4]:match[5]], name: page[match[6]:match[7]], anchor: page[match[8]:match[9]],
			})
		}
	}
	if len(rows) != len(operations) {
		t.Fatalf("got %d documented paths, want %d", len(rows), len(operations))
	}
	statusRow := regexp.MustCompile(`(?m)^\| (\[)?([2-5][0-9]{2})(?: |\])`)
	for _, row := range rows {
		route, name, filename, anchor := row.route, row.name, row.page, row.anchor
		columns := strings.Split(row.source, "|")
		if len(columns) != 6 {
			t.Errorf("%s has no Request, Response, success and error columns", route)
			continue
		}
		requestCell, responseCell, successCell, errorCell := strings.TrimSpace(columns[1]), strings.TrimSpace(columns[2]), columns[3], columns[4]
		operation := operations[route]
		if name != operation.Connection {
			t.Errorf("%s documents method %s, want %s", route, name, operation.Connection)
			continue
		}
		delete(operations, route)
		page := pages[filename]
		heading := "## " + name + "\n\n"
		_, section, ok := strings.Cut(page, heading)
		section, _, _ = strings.Cut(section, "\n## ")
		if !ok || anchor != strings.ToLower(name) || row.rowAnchor != anchor ||
			!strings.Contains(section, "`"+route+"`") || !strings.Contains(section, "](#index-"+anchor+")") ||
			!strings.Contains(section, "conn."+name+"(") || !strings.Contains(section, "### Responses") {
			t.Errorf("%s has no linked reference section with a return to the table", route)
			continue
		}
		var statuses []string
		for _, status := range operation.Responses {
			statusAnchor := anchor + "-http-" + status
			link := "[" + status + "](#" + statusAnchor + ")"
			if strings.HasPrefix(status, "2") {
				heading := "#### " + name + " HTTP " + status + "\n"
				if !strings.Contains(successCell, link+" — ") || !strings.Contains(section, heading) {
					t.Errorf("%s index does not link to the description of HTTP %s", route, status)
				}
				checkModelBacklink(t, pages, responseCell, filename+"#"+statusAnchor)
			} else if !strings.Contains(errorCell, link) ||
				!strings.Contains(section, `<a name="`+statusAnchor+`"></a>`) {
				t.Errorf("%s index does not link to its HTTP %s error", route, status)
			}
		}
		if requestCell != "No body" {
			checkModelBacklink(t, pages, requestCell, filename+"#"+anchor+"-request")
		}
		for _, row := range statusRow.FindAllStringSubmatch(section, -1) {
			statuses = append(statuses, row[2])
			if row[2][0] != '2' && !strings.Contains(section, "../errors.md#http-"+row[2]+")") {
				t.Errorf("%s has no error guide link for HTTP %s", route, row[2])
			}
		}
		if !slices.Equal(statuses, operation.Responses) {
			t.Errorf("%s documents statuses %v, want %v", route, statuses, operation.Responses)
		}
		method, ok := reflect.TypeFor[*syrve.Connection]().MethodByName(name)
		if !ok {
			t.Errorf("%s has no matching Connection method", name)
			continue
		}
		switch {
		case name == "RefreshAccessToken":
			if !strings.Contains(requestCell, "`V2AccessTokenRequest`") ||
				!strings.Contains(responseCell, "`Token`") {
				t.Error("authentication row must show the wire model and SDK Token")
			}
		case method.Type.NumOut() == 1:
			if responseCell != "No body" {
				t.Errorf("%s documents a response model for a bodyless operation", route)
			}
		default:
			// Reflection resolves type aliases. The signature preserves the
			// public name callers see, including aliases for JSON objects.
			_, signature, _ := strings.Cut(section, "\n"+name+"(")
			signature, _, _ = strings.Cut(signature, "\n")
			_, responseType, declared := strings.Cut(signature, ") (")
			responseType, trimmed := strings.CutSuffix(responseType, ", error)")
			if !declared || !trimmed || !strings.Contains(responseCell, "`"+responseType+"`") {
				t.Errorf("%s index does not identify its public Go response type", route)
			}
			_, success, found := strings.Cut(section, "#### "+name+" HTTP ")
			if !found {
				t.Errorf("%s has no success body reference", route)
			} else {
				checkReferenceExample(t, route+" response", success, method.Type.Out(0))
			}
		}
		_, requestType, hasRequest := strings.Cut(section, "var request syrvecloud.")
		if !hasRequest {
			if name != "RefreshAccessToken" && requestCell != "No body" {
				t.Errorf("%s documents a request model for a bodyless operation", route)
			}
			continue
		}
		requestType, _, _ = strings.Cut(requestType, "\n")
		if !strings.Contains(requestCell, "`"+requestType+"`") && !strings.Contains(requestCell, "`*"+requestType+"`") {
			t.Errorf("%s index does not identify request model %s", route, requestType)
		}
		if method.Type.NumIn() < 3 {
			t.Errorf("%s has no request argument", route)
			continue
		}
		if !strings.Contains(section, "| JSON field | Description |") &&
			!strings.Contains(section, "OpenAPI does not list individual fields for this body.") {
			t.Errorf("%s has no request field descriptions", route)
		}
		checkReferenceExample(t, route+" request", section, method.Type.In(2))
	}
}

var modelLink = regexp.MustCompile(`\]\((models-[a-z0-9-]+\.md)#([a-z0-9-]+)\)`)

func checkModelBacklink(t *testing.T, pages map[string]string, cell, target string) {
	t.Helper()
	match := modelLink.FindStringSubmatch(cell)
	if match == nil {
		return
	}
	filename, anchor := match[1], match[2]
	page, ok := pages[filename]
	if !ok {
		data, err := os.ReadFile(filepath.Join("../../docs/reference", filename))
		if err != nil {
			t.Fatal(err)
		}
		page = string(data)
		pages[filename] = page
	}
	_, section, ok := strings.Cut(page, "## "+anchor+"\n")
	section, _, _ = strings.Cut(section, "\n## ")
	if !ok || !strings.Contains(section, "]("+target+")") {
		t.Errorf("%s#%s has no link back to %s", filename, anchor, target)
	}
}

func checkReferenceExample(t *testing.T, label, section string, typ reflect.Type) {
	t.Helper()
	_, example, hasJSON := strings.Cut(section, "```json\n")
	example, _, isClosed := strings.Cut(example, "\n```")
	if !hasJSON || !isClosed {
		t.Errorf("%s documentation has no JSON example", label)
		return
	}
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if err := json.Unmarshal([]byte(example), reflect.New(typ).Interface()); err != nil {
		t.Errorf("%s example does not decode as %s: %v", label, typ, err)
	}
}

func TestComboSizeIDsRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "omitted"},
		{name: "null", value: "null"},
		{name: "UUID", value: `"00000000-0000-4000-8000-000000000001"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sizeField, priceField string
			if tt.value != "" {
				sizeField = `,"sizeId":` + tt.value
				priceField = `"comboSizeId":` + tt.value
			}
			input := `{"size":{"name":"Medium"` + sizeField + `},"price":{` + priceField + `}}`
			var reply struct {
				Size  syrve.ContractsNomenclatureV3ComboSize      `json:"size"`
				Price syrve.ContractsNomenclatureV3ComboSizePrice `json:"price"`
			}
			if err := json.Unmarshal([]byte(input), &reply); err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(reply)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]map[string]json.RawMessage
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			if size, price := string(fields["size"]["sizeId"]), string(fields["price"]["comboSizeId"]); size != tt.value || price != tt.value {
				t.Fatalf("got sizeId %q and comboSizeId %q, want %q for both", size, price, tt.value)
			}
		})
	}
}

func TestFinanceProtocolHeaderPreservesTimeoutMethods(t *testing.T) {
	calls := 0
	conn := paginationConnection(t, "/api/finance/v1/account/list", func(w http.ResponseWriter, r *http.Request) {
		calls++
		timeout, version := "19", ""
		if calls == 2 {
			timeout, version = "15", "6.3.1136.0"
		}
		if r.Header.Get("Timeout") != timeout || r.Header.Get("X-Resto-Protocol-Version") != version {
			t.Errorf("unexpected finance request headers on call %d", calls)
		}
		sendJSON(w, http.StatusOK, `{"accounts":[],"count":0}`)
	})
	ctx := t.Context()
	req := syrve.FinanceV1AccountListRequest{Limit: 1}
	if result, err := conn.ListFinanceAccountsV1(ctx, req, new(19)); err != nil || result == nil {
		t.Fatalf("typed account list got %v, %v", result, err)
	}
	params := &syrve.FinanceV1AccountListParams{Timeout: new(15), XRestoProtocolVersion: new("6.3.1136.0")}
	if resp, err := conn.FinanceV1AccountListWithResponse(ctx, params, req); err != nil || resp.JSON200 == nil {
		t.Fatalf("wire account list got %v, %v", resp, err)
	}
}

func TestOptionalProductCodeIsOmitted(t *testing.T) {
	for _, request := range []any{syrve.NomenclatureProductCreateRequest{}, syrve.NomenclatureProductUpdateRequest{}} {
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["code"]; ok {
			t.Errorf("%T unexpectedly sent a zero product code", request)
		}
	}
}

func TestTypedMethodsReturnCreatedAndEmptyResponses(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/access_token":
			sendToken(w, "test-token")
		case "/api/nomenclature/v2/product/create":
			if r.Header.Get("Timeout") != "19" {
				t.Error("did not send the requested timeout")
			}
			var req struct {
				Name string
				Code string
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
				req.Name != "Example" || req.Code != "sample-001" {
				t.Errorf("unexpected product request: %+v, %v", req, err)
			}
			sendJSON(w, http.StatusCreated, fmt.Sprintf(`{"productId":%q}`, orgID))
		case "/api/1/deliveries/update_tracking_link":
			if r.Header.Get("Timeout") != "15" {
				t.Error("did not set default timeout")
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || len(body) != 0 {
				t.Errorf("nil optional body was not omitted: %q, %v", body, err)
			}
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	conn, err := syrve.Connect(t.Context(), testConfig(server, "key"))
	if err != nil {
		t.Fatal(err)
	}
	product, err := conn.CreateNomenclatureProductV2(t.Context(), syrve.NomenclatureV2ProductCreateJSONRequestBody{
		AmountUnitId: syrve.UUID{15: 1}, Name: "Example", Code: "sample-001", Type: "DISH",
	}, new(19))
	if err != nil || product == nil || product.ProductId == nil || product.ProductId.String() != orgID {
		t.Fatalf("unexpected result %+v, %v", product, err)
	}
	if err := conn.UpdateDeliveryTrackingLinkV1(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshAccessTokenUpdatesConnection(t *testing.T) {
	var exchanges atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/access_token" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		number := exchanges.Add(1)
		if number == 2 && r.Header.Get("Timeout") != "17" {
			t.Error("explicit token exchange lost its timeout")
		}
		sendToken(w, fmt.Sprintf("token-%d", number))
	}))
	defer server.Close()
	conn, err := syrve.Connect(t.Context(), testConfig(server, "key"))
	if err != nil {
		t.Fatal(err)
	}
	token, err := conn.RefreshAccessToken(t.Context(), new(17))
	if err != nil || token.Value != "token-2" {
		t.Fatalf("refresh returned the wrong token, %v", err)
	}
	cached, err := conn.AccessToken(t.Context())
	if err != nil || cached != token || exchanges.Load() != 2 {
		t.Fatalf("refreshed token is unavailable from the connection, %v", err)
	}
}
