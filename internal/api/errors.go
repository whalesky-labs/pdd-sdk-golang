package api

import "fmt"

// APIError reports a platform rejection. Error omits provider text which can contain request values.
type APIError struct {
	Code       string
	SubCode    string
	RequestID  string
	Message    string
	SubMessage string
}

func (e *APIError) Error() string { return fmt.Sprintf("pdd: API error %s", e.Code) }

// HTTPError reports a non-2xx status. Redirects are never followed.
type HTTPError struct{ StatusCode int }

func (e *HTTPError) Error() string { return fmt.Sprintf("pdd: HTTP status %d", e.StatusCode) }

// TransportError hides the signed URL and preserves context cancellation and timeouts.
type TransportError struct{ cause error }

func (e *TransportError) Error() string { return "pdd: transport failed" }
func (e *TransportError) Unwrap() error { return e.cause }

// ValidationError identifies invalid configuration or input without echoing the value.
type ValidationError struct{ Field string }

func (e *ValidationError) Error() string { return "pdd: invalid " + e.Field }

// DecodeError identifies malformed JSON and incompatible response shapes.
type DecodeError struct{ Field string }

func (e *DecodeError) Error() string { return "pdd: invalid response field " + e.Field }
