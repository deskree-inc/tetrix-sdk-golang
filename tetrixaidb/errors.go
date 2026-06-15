package tetrixaidb

import "fmt"

// ErrorCode represents standardized protocol error codes.
type ErrorCode string

const (
	ErrInvalidArgument    ErrorCode = "INVALID_ARGUMENT"
	ErrNotFound           ErrorCode = "NOT_FOUND"
	ErrAlreadyExists      ErrorCode = "ALREADY_EXISTS"
	ErrVersionConflict    ErrorCode = "VERSION_CONFLICT"
	ErrRateLimited        ErrorCode = "RATE_LIMITED"
	ErrUnauthenticated    ErrorCode = "UNAUTHENTICATED"
	ErrPermissionDenied   ErrorCode = "PERMISSION_DENIED"
	ErrBackendUnavailable ErrorCode = "BACKEND_UNAVAILABLE"
	ErrInternal           ErrorCode = "INTERNAL_ERROR"
	ErrConnectionError    ErrorCode = "CONNECTION_ERROR"
	ErrTimeout            ErrorCode = "TIMEOUT"
)

// TetrixError is the error type returned by all SDK operations.
type TetrixError struct {
	Code      ErrorCode
	Message   string
	Retryable bool
	Details   map[string]any
}

func (e *TetrixError) Error() string {
	return fmt.Sprintf("tetrixaidb: %s: %s", e.Code, e.Message)
}

// Is supports errors.Is matching by error code.
func (e *TetrixError) Is(target error) bool {
	if t, ok := target.(*TetrixError); ok {
		return e.Code == t.Code
	}
	return false
}

func newError(code ErrorCode, message string, retryable bool) *TetrixError {
	return &TetrixError{Code: code, Message: message, Retryable: retryable}
}

func newProtocolError(pe *protocolError) *TetrixError {
	if pe == nil {
		return newError(ErrInternal, "unknown error", false)
	}
	return &TetrixError{
		Code:      ErrorCode(pe.Code),
		Message:   pe.Message,
		Retryable: pe.Retryable,
		Details:   pe.Details,
	}
}

// protocolError is the JSON shape returned in response envelopes.
type protocolError struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}
