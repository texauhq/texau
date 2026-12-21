package engines

import "fmt"

// HTTPError represents an HTTP error with a status code and raw response body.
// Shared by datasource, processor, and output engines to enable type-safe 404 handling.
type HTTPError struct {
	StatusCode int
	Message    string
	Body       string
}

func (e *HTTPError) Error() string {
	return e.Message
}

// NewHTTPError creates an HTTPError for the given status code and response body.
func NewHTTPError(statusCode int, body string) *HTTPError {
	return &HTTPError{
		StatusCode: statusCode,
		Message:    fmt.Sprintf("API returned %d: %s", statusCode, body),
		Body:       body,
	}
}
