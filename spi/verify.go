// Package spi verifies incoming ARK gateway requests for service providers.
package spi

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
)

var ErrInvalidSignature = errors.New("pdd: invalid ARK signature")

type Service struct{ secret string }

func New(secret string) *Service { return &Service{secret: secret} }

// Verify reads up to 32 MiB and returns the exact signed body for business decoding.
func (s *Service) Verify(r *http.Request) ([]byte, error) {
	if s == nil || strings.TrimSpace(s.secret) == "" || r == nil || r.Body == nil {
		return nil, ErrInvalidSignature
	}
	signs := r.Header.Values("pdd-sign")
	if len(signs) != 1 || len(signs[0]) != md5.Size*2 {
		return nil, ErrInvalidSignature
	}
	const limit = 32 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, ErrInvalidSignature
	}
	h := md5.New()
	io.WriteString(h, s.secret)
	h.Write(body)
	io.WriteString(h, s.secret)
	expected := strings.ToUpper(hex.EncodeToString(h.Sum(nil)))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(signs[0])) != 1 {
		return nil, ErrInvalidSignature
	}
	return body, nil
}
