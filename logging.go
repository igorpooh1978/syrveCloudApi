package syrvecloud

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Logger receives structured SDK events. *slog.Logger implements this
// interface. A logger can be called concurrently by the Connection.
type Logger interface {
	Enabled(ctx context.Context, level slog.Level) bool
	LogAttrs(ctx context.Context, level slog.Level, message string, attrs ...slog.Attr)
}

// LevelTrace enables HTTP attempt tracing below the standard debug level.
const LevelTrace slog.Level = slog.LevelDebug - 4

type requestLog struct {
	operation string
	started   time.Time
}

func (s *session) log(ctx context.Context, level slog.Level, message string, attrs ...slog.Attr) {
	if s.logger != nil && s.logger.Enabled(ctx, level) {
		s.logger.LogAttrs(ctx, level, message, attrs...)
	}
}

func logOperation(req *http.Request) string {
	operation := req.Method + " " + req.URL.Path
	if _, ok := documentedHTTPRoutes[operation]; ok {
		return operation
	}
	// A request editor may change the URL or method. Never emit a value that
	// did not originate in the public route catalog.
	return "unknown"
}

func (s *session) startRequestLog(req *http.Request) requestLog {
	if s.logger == nil {
		return requestLog{}
	}
	operation := logOperation(req)
	s.log(req.Context(), LevelTrace, "syrvecloud.http.start", slog.String("operation", operation))
	return requestLog{operation: operation, started: time.Now()}
}

func (s *session) finishRequestLog(req *http.Request, log requestLog, resp *http.Response, err error) {
	if log.started.IsZero() {
		return
	}
	ctx := req.Context()
	duration := slog.Int64("duration_ms", time.Since(log.started).Milliseconds())
	operation := slog.String("operation", log.operation)
	if err != nil {
		level, kind := transportLogKind(err)
		s.log(ctx, level, "syrvecloud.http.failed", operation, duration, slog.String("error_kind", kind))
		return
	}
	level := slog.LevelDebug
	switch {
	case resp.StatusCode >= http.StatusInternalServerError:
		level = slog.LevelError
	case resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices:
		level = slog.LevelWarn
	}
	s.log(ctx, level, "syrvecloud.http.response", operation, duration,
		slog.Int("http_status", resp.StatusCode))
}

func transportLogKind(err error) (slog.Level, string) {
	if errors.Is(err, context.Canceled) {
		return slog.LevelDebug, "canceled"
	}
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		return slog.LevelError, "timeout"
	}
	return slog.LevelError, "transport"
}
