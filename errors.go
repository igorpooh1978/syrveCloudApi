package syrvecloud

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"io"
	"net/http"
)

// APIError represents a non-2xx response from Syrve Cloud. Error text is limited
// to the operation and status. Message and Details may contain data from Syrve.
type APIError struct {
	Method        string
	Path          string
	StatusCode    int
	Code          string
	ErrorCode     string
	Message       string
	CorrelationID string
	RetryAfter    string
	Details       jsontext.Value
}

// Error returns the HTTP operation and status without the server payload.
func (e *APIError) Error() string {
	return fmt.Sprintf("syrvecloud: %s %s: HTTP %d", e.Method, e.Path, e.StatusCode)
}

type errorFields struct {
	Error            jsontext.Value `json:"error"`
	Code             string         `json:"code"`
	ErrorCode        string         `json:"errorCode"`
	ErrorDescription string         `json:"errorDescription"`
	Message          string         `json:"message"`
	Description      string         `json:"description"`
	CorrelationID    string         `json:"correlationId"`
	Details          jsontext.Value `json:"details"`
}

func decodeAPIError(req *http.Request, resp *http.Response) *APIError {
	defer resp.Body.Close()
	apiErr := &APIError{
		Method: req.Method, Path: req.URL.Path, StatusCode: resp.StatusCode,
		CorrelationID: resp.Header.Get("X-Correlation-ID"),
		RetryAfter:    resp.Header.Get("Retry-After"),
	}
	// A gateway may return HTML, an empty body or a truncated JSON error.
	// Keep status and headers even when there is no usable Syrve error payload.
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return apiErr
	}
	var fields errorFields
	if err := json.Unmarshal(data, &fields); err != nil {
		return apiErr
	}
	var flatCode string
	var nested errorFields
	switch fields.Error.Kind() {
	case '"':
		if err := json.Unmarshal(fields.Error, &flatCode); err != nil {
			return apiErr
		}
	case '{':
		if err := json.Unmarshal(fields.Error, &nested); err != nil {
			return apiErr
		}
	}
	apiErr.Code = firstString(flatCode, fields.Code, nested.Code, fields.ErrorCode, nested.ErrorCode)
	apiErr.ErrorCode = firstString(fields.ErrorCode, nested.ErrorCode)
	apiErr.Message = firstString(fields.ErrorDescription, fields.Message, fields.Description,
		nested.ErrorDescription, nested.Message, nested.Description)
	apiErr.CorrelationID = firstString(fields.CorrelationID, nested.CorrelationID, apiErr.CorrelationID)
	apiErr.Details = fields.Details
	if len(apiErr.Details) == 0 {
		apiErr.Details = nested.Details
	}
	return apiErr
}

func firstString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func responseError(operation string, status int) error {
	return fmt.Errorf("syrvecloud: %s: expected JSON response, got HTTP %d", operation, status)
}

func unexpectedStatus(operation string, status int) error {
	return fmt.Errorf("syrvecloud: %s: unexpected HTTP %d response", operation, status)
}
