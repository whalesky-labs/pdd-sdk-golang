// Package pdd provides a concurrency-safe Pinduoduo Open Platform client.
package pdd

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/whalesky-labs/pdd-sdk-golang/internal/api"
	"github.com/whalesky-labs/pdd-sdk-golang/types"
)

type (
	Option          = api.Option
	ID              = types.ID
	File            = types.File
	Gateway         = api.Gateway
	APIError        = api.APIError
	ValidationError = api.ValidationError
	TransportError  = api.TransportError
	HTTPError       = api.HTTPError
	DecodeError     = api.DecodeError
)

const (
	POP           = api.POP
	ARK           = api.ARK
	FILE          = api.FILE
	SourceVersion = api.SourceVersion
)

// Ptr distinguishes a provided zero or false from an absent parameter.
func Ptr[T any](value T) *T                     { return &value }
func WithTimeout(timeout time.Duration) Option  { return api.WithTimeout(timeout) }
func WithHTTPClient(client *http.Client) Option { return api.WithHTTPClient(client) }

// WithFormEncoding uses PHP-compatible form requests and skips empty strings.
func WithFormEncoding() Option { return api.WithFormEncoding() }

// Raw sends one signed request and returns the complete response including its envelope.
func (c *Client) Raw(ctx context.Context, gateway Gateway, method, token string, params map[string]any) (json.RawMessage, error) {
	var raw json.RawMessage
	err := c.client.Call(ctx, api.Operation{Type: method, Gateway: gateway}, token, params, &raw, nil)
	return raw, err
}
