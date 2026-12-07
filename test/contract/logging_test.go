package contract_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	syrve "github.com/igorpooh1978/syrveCloudApi"
)

func TestInjectedLoggerReportsOnlySafeHTTPFacts(t *testing.T) {
	const (
		apiKey = "sample-sensitive-key"
		token  = "sample-sensitive-token"
		path   = "/api/1/sample-private-path"
		query  = "sample-sensitive-query"
		header = "sample-sensitive-header"
		detail = "sample-sensitive-response"
	)
	var exchanges, organizationCalls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/access_token":
			sendToken(w, fmt.Sprintf("%s-%d", token, exchanges.Add(1)))
		case "/api/1/organizations":
			if organizationCalls.Add(1) == 1 {
				sendJSON(w, http.StatusUnauthorized, `{"error":"EXPIRED","errorDescription":"`+detail+`"}`)
				return
			}
			sendJSON(w, http.StatusOK, `{"organizations":[]}`)
		case path:
			w.Header().Set("X-Correlation-ID", detail)
			sendJSON(w, http.StatusBadGateway, `{"error":"`+detail+`","message":"`+detail+`"}`)
		default:
			t.Error("unexpected test route")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	var output bytes.Buffer
	cfg := testConfig(server, apiKey)
	cfg.Logger = slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{
		Level: syrve.LevelTrace,
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.LevelKey && attr.Value.Any() == syrve.LevelTrace {
				return slog.String(slog.LevelKey, "TRACE")
			}
			return attr
		},
	}))
	conn, err := syrve.Connect(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.GetOrganizations(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	_, err = conn.V1OrganizationsWithResponse(t.Context(), nil, syrve.V1OrganizationsJSONRequestBody{},
		func(_ context.Context, req *http.Request) error {
			req.URL.Path = path
			req.URL.RawQuery = "d=" + query
			req.Header.Set("X-Private", header)
			return nil
		},
	)
	var apiError *syrve.APIError
	if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusBadGateway {
		t.Fatalf("caller lost the typed HTTP error: %v", err)
	}

	logs := output.String()
	for _, secret := range []string{appID, cfg.ClientSecret, apiKey, token, server.URL, path, query, header, detail} {
		if strings.Contains(logs, secret) {
			t.Fatal("an unsafe attribute was emitted")
		}
	}
	type event struct {
		Level      string `json:"level"`
		Message    string `json:"msg"`
		Operation  string `json:"operation"`
		Status     int    `json:"http_status"`
		DurationMS *int64 `json:"duration_ms"`
		Reason     string `json:"reason"`
	}
	levels := map[string]bool{}
	var sawRetry, sawRejection, sawGateway, sawSuccess bool
	for line := range strings.SplitSeq(strings.TrimSpace(logs), "\n") {
		var event event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("invalid structured event: %v", err)
		}
		levels[event.Level] = true
		if event.Message == "syrvecloud.http.retry" && event.Reason == "token_refresh" &&
			event.Operation == "POST /api/1/organizations" {
			sawRetry = true
		}
		if event.Message != "syrvecloud.http.response" {
			continue
		}
		if event.DurationMS == nil || *event.DurationMS < 0 {
			t.Error("HTTP response event is missing its duration")
		}
		switch {
		case event.Status == 200 && event.Operation == "POST /api/1/organizations":
			sawSuccess = true
		case event.Status == 401 && event.Level == "WARN":
			sawRejection = true
		case event.Status == 502 && event.Level == "ERROR" && event.Operation == "unknown":
			sawGateway = true
		}
	}
	for _, level := range []string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR"} {
		if !levels[level] {
			t.Errorf("missing %s event", level)
		}
	}
	if !sawSuccess || !sawRetry || !sawRejection || !sawGateway {
		t.Error("missing the safe events for success, retry, authorization failure, or gateway failure")
	}
}

type loggingTransport func(*http.Request) (*http.Response, error)

func (f loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLoggerRespectsLevelAndOmitsNetworkErrorText(t *testing.T) {
	const secret = "sample-sensitive-network-detail"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sendToken(w, "example-token")
	}))
	defer server.Close()
	var output bytes.Buffer
	cfg := testConfig(server, "key")
	cfg.Logger = slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: slog.LevelError}))
	original := cfg.Transport
	cfg.Transport = loggingTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/api/v2/access_token" {
			return original.RoundTrip(req)
		}
		return nil, fmt.Errorf("%s: %w", secret, context.DeadlineExceeded)
	})
	conn, err := syrve.Connect(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Fatal("the logger ignored its configured threshold")
	}
	if _, err := conn.GetOrganizations(t.Context(), nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("caller lost the timeout error: %v", err)
	}
	logs := output.String()
	if strings.Contains(logs, secret) || strings.Count(logs, "\n") != 1 ||
		!strings.Contains(logs, `"error_kind":"timeout"`) {
		t.Fatal("expected one sanitized network timeout event")
	}
}
