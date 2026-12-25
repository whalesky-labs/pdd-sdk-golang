// Package api provides the shared transport for all PDD gateways.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/whalesky-labs/pdd-sdk-golang/internal/signature"
	"github.com/whalesky-labs/pdd-sdk-golang/types"
)

type Gateway string

const (
	POP  Gateway = "pop"
	ARK  Gateway = "ark"
	FILE Gateway = "file"
)

var endpoints = map[Gateway]string{
	POP:  "https://gw-api.pinduoduo.com/api/router",
	ARK:  "https://ark-api.pinduoduo.com/ark/router",
	FILE: "https://gw-upload.pinduoduo.com/api/upload",
}

type Operation struct {
	Type      string
	Gateway   Gateway
	Wrapper   string
	FileField string
	File      *types.File
}

type Client struct {
	id, secret string
	http       *http.Client
	invalid    string
	form       bool
}

type Option func(*Client)

func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h == nil {
			c.invalid = "HTTP client"
			return
		}
		c.http.Transport = h.Transport
		c.http.Jar = h.Jar
		if h.Timeout > 0 {
			c.http.Timeout = h.Timeout
		}
	}
}
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d <= 0 {
			c.invalid = "timeout"
			return
		}
		c.http.Timeout = d
	}
}
func WithFormEncoding() Option { return func(c *Client) { c.form = true } }

func New(id, secret string, opts ...Option) *Client {
	c := &Client{id: id, secret: secret, http: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if strings.TrimSpace(id) == "" || strings.TrimSpace(secret) == "" {
		c.invalid = "application credentials"
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) ClientID() string { return c.id }

// Normalize once so nested objects and large numbers have identical signed and transmitted values.
func parameters(params any) (map[string]string, error) {
	fields := make(map[string]string)
	if params == nil {
		return fields, nil
	}
	raw, err := json.Marshal(params)
	var values map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &values) != nil {
		return nil, &ValidationError{Field: "params"}
	}
	for key, value := range values {
		if strings.TrimSpace(key) == "" {
			return nil, &ValidationError{Field: "parameter name"}
		}
		if string(value) == "null" {
			continue
		}
		if value[0] == '"' {
			var str string
			if err := json.Unmarshal(value, &str); err != nil {
				return nil, &ValidationError{Field: key}
			}
			fields[key] = str
		} else {
			fields[key] = string(value)
		}
	}
	return fields, nil
}

func (c *Client) signed(op Operation, token string, params any) (map[string]string, error) {
	if strings.TrimSpace(op.Type) == "" || endpoints[op.Gateway] == "" {
		return nil, &ValidationError{Field: "operation"}
	}
	fields, err := parameters(params)
	if err != nil {
		return nil, err
	}
	for k, v := range fields {
		switch k {
		case "version":
			if op.Type != "pdd.train.bill.record" {
				return nil, &ValidationError{Field: k}
			}
		case "timestamp":
			if op.Type != "pdd.cloud.security.event.tracking.login" {
				return nil, &ValidationError{Field: k}
			}
		case "sign", "client_id", "access_token", "type", "data_type":
			return nil, &ValidationError{Field: k}
		}
		if c.form && v == "" {
			delete(fields, k)
		}
	}
	fields["client_id"] = c.id
	fields["type"] = op.Type
	fields["data_type"] = "JSON"
	if _, ok := fields["version"]; !ok {
		fields["version"] = "V1"
	}
	if _, ok := fields["timestamp"]; !ok {
		fields["timestamp"] = strconv.FormatInt(time.Now().Unix(), 10)
	}
	if token != "" {
		if strings.TrimSpace(token) == "" {
			return nil, &ValidationError{Field: "access_token"}
		}
		fields["access_token"] = token
	}
	fields["sign"] = signature.API(c.secret, fields)
	return fields, nil
}

func (c *Client) body(op Operation, fields map[string]string) (io.Reader, string, error) {
	if op.FileField != "" {
		f := op.File
		if f == nil || f.Reader == nil || f.Name == "" || strings.ContainsAny(f.Name, "\r\n") {
			return nil, "", &ValidationError{Field: op.FileField}
		}
		// Buffer only the multipart framing. File bytes do not participate in the signature.
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for k, v := range fields {
			if err := w.WriteField(k, v); err != nil {
				return nil, "", err
			}
		}
		if _, err := w.CreateFormFile(op.FileField, f.Name); err != nil {
			return nil, "", err
		}
		split := buf.Len()
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		body := io.MultiReader(bytes.NewReader(buf.Bytes()[:split]), f.Reader, bytes.NewReader(buf.Bytes()[split:]))
		return body, w.FormDataContentType(), nil
	}
	if c.form {
		form := url.Values{}
		for k, v := range fields {
			form.Set(k, v)
		}
		return strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", nil
	}
	raw, err := json.Marshal(fields)
	return bytes.NewReader(raw), "application/json", err
}

func (c *Client) Call(ctx context.Context, op Operation, token string, params, result any, requestID *string) error {
	if c == nil || ctx == nil {
		return &ValidationError{Field: "client or context"}
	}
	if c.invalid != "" {
		return &ValidationError{Field: c.invalid}
	}
	if err := ctx.Err(); err != nil {
		return &TransportError{cause: err}
	}
	fields, err := c.signed(op, token, params)
	if err != nil {
		return err
	}
	body, contentType, err := c.body(op, fields)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoints[op.Gateway], body)
	if err != nil {
		return &ValidationError{Field: "request"}
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return transportError(ctx, err)
	}
	defer resp.Body.Close()
	const limit = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return transportError(ctx, err)
	}
	if len(raw) > limit {
		return &DecodeError{Field: "body exceeds 32 MiB"}
	}
	return decode(resp.StatusCode, raw, op, result, requestID)
}

func transportError(ctx context.Context, err error) error {
	cause := ctx.Err()
	if errors.Is(err, context.DeadlineExceeded) {
		cause = context.DeadlineExceeded
	}
	return &TransportError{cause: cause}
}
