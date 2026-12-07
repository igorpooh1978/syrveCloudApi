// Package syrvecloud provides a typed HTTP client for Syrve Cloud with per-key
// authentication. Start with Connect, then call a method on the Connection.
package syrvecloud

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultBaseURL is the Syrve Cloud API origin used when Config.BaseURL is empty.
	DefaultBaseURL = "https://api-eu.syrve.live"

	// DefaultTimeoutSeconds is the default Timeout header for Connection methods
	// whose Syrve Cloud operation accepts that header.
	DefaultTimeoutSeconds = 15

	tokenPath       = "/api/v2/access_token"
	legacyTokenPath = "/api/1/access_token"
	tokenLifetime   = time.Hour
	refreshLeadTime = 5 * time.Minute
)

// Config configures a single customer's API connection. AppID, ClientSecret,
// and APIKey are required. The other fields are optional.
type Config struct {
	AppID        string
	ClientSecret string
	APIKey       string

	// BaseURL overrides DefaultBaseURL with a trusted HTTPS origin.
	BaseURL string
	// HTTPTimeout caps each HTTP exchange, including its body. Zero uses 30 seconds.
	HTTPTimeout time.Duration
	// Transport optionally supplies a shared HTTP transport.
	Transport http.RoundTripper
	// TokenStore optionally persists tokens across Connection lifetimes.
	TokenStore TokenStore
	// Logger optionally receives structured events. Nil disables SDK logging.
	Logger Logger
}

// Token holds a bearer credential and its estimated expiry. Treat Value as a secret.
type Token struct {
	Value     string
	ExpiresAt time.Time
}

// TokenScope identifies one API key for an application at one API origin.
// APIKeySHA256 is a hexadecimal SHA-256 digest of the API key.
type TokenScope struct {
	BaseURL      string
	AppID        string
	APIKeySHA256 string
}

// TokenStore is an optional cache supplied by the caller. Implementations must
// be safe for concurrent calls and use the entire scope as the storage key.
// Load returns a zero Token and nil on a miss. Save replaces the scoped token.
type TokenStore interface {
	Load(ctx context.Context, scope TokenScope) (Token, error)
	Save(ctx context.Context, scope TokenScope, token Token) error
}

// Connection is an authenticated Syrve Cloud session for one API key. Its methods
// may be used concurrently. Construct it with Connect and share it by pointer.
type Connection struct {
	*ClientWithResponses
	auth *session
}

type session struct {
	http   *http.Client
	origin *url.URL
	login  V2AccessTokenJSONRequestBody
	store  TokenStore
	scope  TokenScope
	logger Logger

	mu         sync.Mutex
	token      *Token
	refreshing *tokenRefresh
}

type tokenRefresh struct {
	done  chan struct{}
	token *Token
	err   error
}

// Connect opens a connection for one API key. It uses a fresh stored token when
// available and otherwise exchanges the supplied credentials for a new token.
func Connect(ctx context.Context, cfg Config) (*Connection, error) {
	appID, err := uuid.Parse(cfg.AppID)
	if err != nil {
		return nil, errors.New("syrvecloud: AppID must be a UUID")
	}
	if strings.TrimSpace(cfg.ClientSecret) == "" || strings.TrimSpace(cfg.APIKey) == "" {
		return nil, errors.New("syrvecloud: ClientSecret and APIKey are required")
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	origin, err := url.Parse(baseURL)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		(origin.EscapedPath() != "" && origin.EscapedPath() != "/") ||
		origin.RawQuery != "" || origin.ForceQuery || strings.Contains(baseURL, "#") {
		return nil, errors.New("syrvecloud: BaseURL must be an HTTPS origin")
	}
	origin.Path = ""
	origin.RawPath = ""
	if cfg.HTTPTimeout < 0 {
		return nil, errors.New("syrvecloud: HTTPTimeout cannot be negative")
	}
	timeout := cfg.HTTPTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	keyHash := sha256.Sum256([]byte(cfg.APIKey))
	auth := &session{
		http: &http.Client{
			Transport: cfg.Transport,
			Timeout:   timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		origin: origin,
		login: V2AccessTokenJSONRequestBody{
			AppId: appID, ClientSecret: cfg.ClientSecret, ApiKey: cfg.APIKey,
		},
		store:  cfg.TokenStore,
		logger: cfg.Logger,
		scope: TokenScope{
			BaseURL: origin.String(), AppID: appID.String(), APIKeySHA256: hex.EncodeToString(keyHash[:]),
		},
	}
	if auth.store != nil {
		token, err := auth.store.Load(ctx, auth.scope)
		if err != nil {
			return nil, fmt.Errorf("syrvecloud: load token: %w", err)
		}
		auth.token = &token
	}
	if _, err := auth.currentToken(ctx, nil, nil); err != nil {
		return nil, err
	}
	client, err := NewClientWithResponses(origin.String(), WithHTTPClient(auth))
	if err != nil {
		return nil, fmt.Errorf("syrvecloud: initialize client: %w", err)
	}
	auth.log(ctx, slog.LevelInfo, "syrvecloud.session.connected")
	return &Connection{ClientWithResponses: client, auth: auth}, nil
}

// AccessToken returns a copy of the active credential, refreshing it if needed.
// Most callers use Connection methods, which attach the token automatically.
func (c *Connection) AccessToken(ctx context.Context) (Token, error) {
	token, err := c.auth.currentToken(ctx, nil, nil)
	if err != nil {
		return Token{}, err
	}
	return *token, nil
}

// RefreshAccessToken uses POST /api/v2/access_token to refresh the token with
// this connection's credentials or joins a refresh already in flight.
// A nil timeoutSeconds uses the default server timeout of 15 seconds.
func (c *Connection) RefreshAccessToken(ctx context.Context, timeoutSeconds *int) (Token, error) {
	seconds, err := requestTimeout(timeoutSeconds)
	if err != nil {
		return Token{}, err
	}
	token, err := c.auth.currentToken(ctx, nil, &seconds)
	if err != nil {
		return Token{}, err
	}
	return *token, nil
}

func requestTimeout(seconds *int) (int, error) {
	if seconds == nil {
		return DefaultTimeoutSeconds, nil
	}
	if *seconds <= 0 {
		return 0, fmt.Errorf("syrvecloud: timeout must be positive, got %d", *seconds)
	}
	return *seconds, nil
}

func (s *session) currentToken(ctx context.Context, rejected *Token, refreshTimeout *int) (*Token, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if rejected != nil && s.token == rejected {
		s.token = nil
	}
	if refreshTimeout == nil && s.token != nil && strings.TrimSpace(s.token.Value) != "" && time.Until(s.token.ExpiresAt) > refreshLeadTime {
		token := s.token
		s.mu.Unlock()
		return token, nil
	}
	if refresh := s.refreshing; refresh != nil {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-refresh.done:
			return refresh.token, refresh.err
		}
	}
	refresh := &tokenRefresh{done: make(chan struct{})}
	s.refreshing = refresh
	s.mu.Unlock()

	token, err := s.exchange(ctx, refreshTimeout)

	s.mu.Lock()
	if err == nil {
		s.token = token
	}
	refresh.token, refresh.err = token, err
	s.refreshing = nil
	close(refresh.done)
	s.mu.Unlock()
	if err == nil {
		s.log(ctx, slog.LevelInfo, "syrvecloud.token.refreshed")
	}
	return token, err
}

func (s *session) exchange(ctx context.Context, timeoutSeconds *int) (*Token, error) {
	params := &V2AccessTokenParams{Timeout: timeoutSeconds}
	req, err := NewV2AccessTokenRequest(s.origin.String(), params, s.login)
	if err != nil {
		return nil, fmt.Errorf("syrvecloud: build token request: %w", err)
	}
	expiresAt := time.Now().Add(tokenLifetime)
	resp, err := s.send(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	result, err := ParseV2AccessTokenResponse(resp)
	if err != nil {
		return nil, fmt.Errorf("syrvecloud: decode token response: %w", err)
	}
	if result.JSON200 == nil || strings.TrimSpace(result.JSON200.Token) == "" {
		return nil, fmt.Errorf("syrvecloud: POST %s: missing token in HTTP %d response", tokenPath, result.StatusCode())
	}
	token := &Token{Value: result.JSON200.Token, ExpiresAt: expiresAt}
	if s.store != nil {
		if err := s.store.Save(ctx, s.scope, *token); err != nil {
			return nil, fmt.Errorf("syrvecloud: save token: %w", err)
		}
	}
	return token, nil
}

func (s *session) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != s.origin.Scheme || req.URL.Host != s.origin.Host || req.URL.User != nil ||
		(req.Host != "" && req.Host != s.origin.Host) {
		closeUnsentBody(req)
		return nil, errors.New("syrvecloud: request targets a different API origin")
	}
	if req.URL.Path == tokenPath || req.URL.Path == legacyTokenPath {
		return s.send(req)
	}

	ctx := req.Context()
	token, err := s.currentToken(ctx, nil, nil)
	if err != nil {
		closeUnsentBody(req)
		return nil, err
	}
	request := req.Clone(ctx)
	request.Header.Set("Authorization", "Bearer "+token.Value)
	resp, err := s.send(request)
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusUnauthorized {
		return resp, err
	}

	// Typed requests have GetBody. Raw streaming bodies cannot be replayed.
	if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
		s.invalidate(token)
		return nil, err
	}
	fresh, err := s.currentToken(ctx, token, nil)
	if err != nil {
		return nil, err
	}
	request = req.Clone(ctx)
	if req.GetBody != nil {
		request.Body, err = req.GetBody()
		if err != nil {
			return nil, fmt.Errorf("syrvecloud: recreate request body: %w", err)
		}
	}
	request.Header.Set("Authorization", "Bearer "+fresh.Value)
	if s.logger != nil {
		s.log(ctx, slog.LevelDebug, "syrvecloud.http.retry", slog.String("operation", logOperation(request)),
			slog.String("reason", "token_refresh"))
	}
	resp, err = s.send(request)
	if errors.As(err, &apiError) && apiError.StatusCode == http.StatusUnauthorized {
		s.invalidate(fresh)
	}
	return resp, err
}

// On errors before http.Client.Do, the SDK still owns the request body.
func closeUnsentBody(req *http.Request) {
	if req.Body != nil {
		req.Body.Close()
	}
}

func (s *session) invalidate(token *Token) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == token {
		s.token = nil
	}
}

func (s *session) send(req *http.Request) (*http.Response, error) {
	requestLog := s.startRequestLog(req)
	resp, err := s.http.Do(req)
	s.finishRequestLog(req, requestLog, resp, err)
	if err != nil {
		return nil, fmt.Errorf("syrvecloud: %s %s: %w", req.Method, req.URL.Path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, decodeAPIError(req, resp)
	}
	return resp, nil
}
