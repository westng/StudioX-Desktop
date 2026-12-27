package cloud

import "fmt"

// ErrorCode is a stable, non-sensitive classification for a Cloud failure.
type ErrorCode string

const (
	ErrorInvalidConfig      ErrorCode = "invalid_config"
	ErrorInvalidRequest     ErrorCode = "invalid_request"
	ErrorTransport          ErrorCode = "transport"
	ErrorTimeout            ErrorCode = "timeout"
	ErrorUnauthorized       ErrorCode = "unauthorized"
	ErrorForbidden          ErrorCode = "forbidden"
	ErrorNotFound           ErrorCode = "not_found"
	ErrorConflict           ErrorCode = "conflict"
	ErrorInvalidResponse    ErrorCode = "invalid_response"
	ErrorServer             ErrorCode = "server"
	ErrorRateLimited        ErrorCode = "rate_limited"
	ErrorTicketMismatch     ErrorCode = "ticket_mismatch"
	ErrorTicketExpired      ErrorCode = "ticket_expired"
	ErrorTicketProxyPreview ErrorCode = "ticket_proxy_preview"
	ErrorPreviewPreparing   ErrorCode = "preview_preparing"
	ErrorPreviewUnavailable ErrorCode = "preview_unavailable"
)

// Error deliberately contains a stable message and status only. It never stores
// a bearer token, ticket, URL or raw response body.
type Error struct {
	Code              ErrorCode
	Status            int
	Message           string
	Retryable         bool
	RetryAfterSeconds int
	Cause             error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return fmt.Sprintf("cloud %s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("cloud %s", e.Code)
}

func (e *Error) Unwrap() error { return e.Cause }

// PublicCode exposes only the stable classification, never server text or
// request details, so presentation layers can show a safe actionable message.
func (e *Error) PublicCode() string {
	if e == nil {
		return ""
	}
	return string(e.Code)
}

func invalidResponse(message string, cause error) *Error {
	return &Error{Code: ErrorInvalidResponse, Message: message, Cause: cause}
}
