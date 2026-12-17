package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	syrve "github.com/igorpooh1978/syrveCloudApi"
	"github.com/oapi-codegen/nullable"
)

const (
	appID = "00000000-0000-4000-8000-000000000001"
	orgID = "00000000-0000-4000-8000-000000000002"
)

func testConfig(server *httptest.Server, key string) syrve.Config {
	return syrve.Config{
		AppID: appID, ClientSecret: "example-secret", APIKey: key,
		BaseURL: server.URL, Transport: server.Client().Transport, HTTPTimeout: 5 * time.Second,
	}
}

func sendJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprint(w, body)
}

func sendToken(w http.ResponseWriter, token string) {
	sendJSON(w, http.StatusOK, fmt.Sprintf(`{"token":%q,"correlationId":%q}`, token, orgID))
}

func TestOrganizationsRefreshAndReplay(t *testing.T) {
	var exchanges, settingsCalls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request: %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		switch r.URL.Path {
		case "/api/v2/access_token":
			var credentials map[string]string
			if err := json.Unmarshal(body, &credentials); err != nil {
				t.Error(err)
			}
			if credentials["appId"] != appID || credentials["clientSecret"] != "example-secret" ||
				credentials["apiKey"] != "tenant-A" || r.Header.Get("Authorization") != "" {
				t.Error("unexpected authorization request")
			}
			sendToken(w, fmt.Sprintf("token-%d", exchanges.Add(1)))
		case "/api/1/organizations":
			if r.Header.Get("Authorization") != "Bearer token-1" || r.Header.Get("Timeout") != "15" ||
				string(body) != "{}" {
				t.Errorf("unexpected organizations request: %s", body)
			}
			sendJSON(w, http.StatusOK, fmt.Sprintf(`{"correlationId":%q,"organizations":[{"id":%q,"name":"Example"}]}`, orgID, orgID))
		case "/api/1/organizations/settings":
			if r.Header.Get("Timeout") != "20" || string(body) != fmt.Sprintf(`{"organizationIds":[%q]}`, orgID) {
				t.Errorf("unexpected settings request: %s", body)
			}
			if settingsCalls.Add(1) == 1 {
				if r.Header.Get("Authorization") != "Bearer token-1" {
					t.Error("first request did not use cached token")
				}
				sendJSON(w, http.StatusUnauthorized, `{"error":"EXPIRED"}`)
				return
			}
			if r.Header.Get("Authorization") != "Bearer token-2" {
				t.Error("replay did not use refreshed token")
			}
			sendJSON(w, http.StatusOK, fmt.Sprintf(`{"correlationId":%q,"organizations":[]}`, orgID))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client, err := syrve.Connect(t.Context(), testConfig(server, "tenant-A"))
	if err != nil {
		t.Fatal(err)
	}
	orgs, err := client.GetOrganizations(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(orgs.Organizations) != 1 || orgs.Organizations[0].Id.String() != orgID {
		t.Fatalf("unexpected organizations: %+v", orgs)
	}
	request := &syrve.OrganizationsSettingsRequest{
		OrganizationIds: nullable.NewNullableWithValue([]syrve.UUID{orgs.Organizations[0].Id}),
	}
	settings, err := client.GetOrganizationsSettings(t.Context(), request, new(20))
	if err != nil || settings.CorrelationId.String() != orgID {
		t.Fatalf("unexpected settings: %+v, %v", settings, err)
	}
	token, err := client.AccessToken(t.Context())
	if err != nil || token.Value != "token-2" || time.Until(token.ExpiresAt) < 55*time.Minute {
		t.Fatal("refreshed token is unavailable")
	}
	if exchanges.Load() != 2 || settingsCalls.Load() != 2 {
		t.Fatalf("got %d token requests, %d settings requests", exchanges.Load(), settingsCalls.Load())
	}
}

type memoryStore struct {
	mu     sync.Mutex
	tokens map[syrve.TokenScope]syrve.Token
}

func (s *memoryStore) Load(_ context.Context, scope syrve.TokenScope) (syrve.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokens[scope], nil
}

func (s *memoryStore) Save(_ context.Context, scope syrve.TokenScope, token syrve.Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[scope] = token
	return nil
}

func TestTokenStoreIsolatesKeysAndReloads(t *testing.T) {
	var exchanges atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var auth struct{ APIKey string }
		if err := json.NewDecoder(r.Body).Decode(&auth); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		exchanges.Add(1)
		sendToken(w, "token-for-"+auth.APIKey)
	}))
	defer server.Close()
	store := &memoryStore{tokens: make(map[syrve.TokenScope]syrve.Token)}

	for _, key := range []string{"tenant-A", "tenant-B", "tenant-A", "tenant-B"} {
		cfg := testConfig(server, key)
		cfg.TokenStore = store
		conn, err := syrve.Connect(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		token, err := conn.AccessToken(t.Context())
		if err != nil || token.Value != "token-for-"+key {
			t.Fatalf("wrong token for %s", key)
		}
	}
	if exchanges.Load() != 2 {
		t.Fatalf("got %d exchanges, want two", exchanges.Load())
	}
}

func TestConcurrentUnauthorizedSharesRefresh(t *testing.T) {
	const clients = 4
	var exchanges, oldRequests atomic.Int32
	allOld := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/access_token" {
			sendToken(w, fmt.Sprintf("token-%d", exchanges.Add(1)))
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer token-1":
			if oldRequests.Add(1) == clients {
				close(allOld)
			}
			select {
			case <-allOld:
			case <-r.Context().Done():
				return
			}
			sendJSON(w, http.StatusUnauthorized, `{"error":"EXPIRED"}`)
		case "Bearer token-2":
			sendJSON(w, http.StatusOK, fmt.Sprintf(`{"correlationId":%q,"organizations":[]}`, orgID))
		default:
			t.Error("unexpected token")
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer server.Close()

	client, err := syrve.Connect(t.Context(), testConfig(server, "tenant-A"))
	if err != nil {
		t.Fatal(err)
	}
	var calls sync.WaitGroup
	for range clients {
		calls.Go(func() {
			if _, err := client.GetOrganizations(t.Context(), nil, nil); err != nil {
				t.Error(err)
			}
		})
	}
	calls.Wait()
	if exchanges.Load() != 2 {
		t.Fatalf("got %d exchanges, want two", exchanges.Load())
	}
}

func TestInventoryUpdateConflict(t *testing.T) {
	conn := paginationConnection(t, "/api/inventory/v2/disassemble_document/update", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, http.StatusConflict, `{"error":"DOCUMENT_NOT_DRAFT"}`)
	})
	result, err := conn.UpdateInventoryDisassembleDocumentV2(t.Context(), syrve.InventoryV2DisassembleDocumentUpdateRequest{}, nil)
	var apiErr *syrve.APIError
	if result != nil || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		t.Fatalf("got result %v and error %v, want nil and an HTTP 409 APIError", result, err)
	}
}

func TestAPIErrors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		code       string
		detailCode string
		message    string
		exchanges  int32
	}{
		{"flat", 403, `{"error":"DENIED","errorDescription":"sample description"}`, "DENIED", "", "sample description", 1},
		{"extended", 400, `{"code":"Validation","errorCode":"INVALID","message":"sample description"}`, "Validation", "INVALID", "sample description", 1},
		{"nested", 400, `{"error":{"code":"Validation","message":"sample description"}}`, "Validation", "", "sample description", 1},
		{"gateway", 429, "<html>gateway</html>", "", "", "", 1},
		{"second unauthorized", 401, `{"error":"DENIED"}`, "DENIED", "", "", 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var exchanges, calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v2/access_token" {
					exchanges.Add(1)
					sendToken(w, "sample-token")
					return
				}
				calls.Add(1)
				w.Header().Set("X-Correlation-ID", orgID)
				w.Header().Set("Retry-After", "12")
				sendJSON(w, test.status, test.body)
			}))
			defer server.Close()
			client, err := syrve.Connect(t.Context(), testConfig(server, "tenant-A"))
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.GetOrganizations(t.Context(), nil, nil)
			var apiErr *syrve.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("expected APIError, got %v", err)
			}
			if apiErr.StatusCode != test.status || apiErr.Code != test.code ||
				apiErr.ErrorCode != test.detailCode || apiErr.Message != test.message ||
				apiErr.CorrelationID != orgID || apiErr.RetryAfter != "12" {
				t.Fatalf("unexpected API error: %+v", *apiErr)
			}
			if strings.Contains(err.Error(), "sample description") {
				t.Fatal("default error text includes the remote message")
			}
			if exchanges.Load() != test.exchanges || calls.Load() != test.exchanges {
				t.Fatalf("got %d exchanges and %d calls", exchanges.Load(), calls.Load())
			}
		})
	}
}

func TestNomenclatureProductList(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/access_token":
			sendToken(w, "example-token")
		case "/api/nomenclature/v2/product/list":
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer example-token" {
				t.Error("nomenclature did not use the authenticated transport")
			}
			var body map[string]int
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || body["limit"] != 100 {
				t.Errorf("unexpected list request: %v, %v", body, err)
			}
			sendJSON(w, http.StatusOK, `{"items":[{"code":"sample-001","name":"Example"}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client, err := syrve.Connect(t.Context(), testConfig(server, "tenant-A"))
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.NomenclatureV2ProductListWithResponse(t.Context(), nil,
		syrve.NomenclatureV2ProductListJSONRequestBody{Limit: new(100)})
	if err != nil {
		t.Fatal(err)
	}
	if response.JSON200 == nil || response.JSON200.Items == nil || len(*response.JSON200.Items) != 1 {
		t.Fatal("expected one typed product")
	}
	product := (*response.JSON200.Items)[0]
	if product.Code == nil || *product.Code != "sample-001" || product.Name == nil || *product.Name != "Example" {
		t.Fatal("product fields lost during decoding")
	}
}
