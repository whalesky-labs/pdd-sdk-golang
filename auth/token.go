// Package auth implements merchant, mobile, and Duo Duo Ke authorization.
package auth

import (
	"context"
	"net/url"
	"strings"

	"github.com/whalesky-labs/pdd-sdk-golang/internal/api"
	"github.com/whalesky-labs/pdd-sdk-golang/services/tools"
)

type Token = tools.PopAuthTokenCreateResult
type Service struct{ client *api.Client }

func New(client *api.Client) *Service { return &Service{client: client} }

type Channel string

const (
	Merchant Channel = "merchant"
	Ddk      Channel = "ddk"
	Mobile   Channel = "mobile"
)

func (s *Service) AuthorizeURL(channel Channel, redirectURI, state string) (string, error) {
	u, err := url.Parse(redirectURI)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", &api.ValidationError{Field: "redirect_uri"}
	}
	query := url.Values{"client_id": {s.client.ClientID()}, "redirect_uri": {redirectURI}, "response_type": {"code"}}
	if state != "" {
		query.Set("state", state)
	}
	var base string
	switch channel {
	case Merchant:
		base = "https://mms.pinduoduo.com/open.html"
	case Ddk:
		base = "https://jinbao.pinduoduo.com/open.html"
	case Mobile:
		base = "https://mai.pinduoduo.com/h5-login.html"
		query.Set("view", "h5")
	default:
		return "", &api.ValidationError{Field: "channel"}
	}
	return base + "?" + query.Encode(), nil
}

func (s *Service) CreateTokenByCode(ctx context.Context, code string) (*Token, error) {
	if strings.TrimSpace(code) == "" {
		return nil, &api.ValidationError{Field: "code"}
	}
	token, err := tools.New(s.client).PopAuthTokenCreate(ctx, "", &tools.PopAuthTokenCreateParams{Code: &code})
	if err != nil {
		return nil, err
	}
	return validated(token)
}

func (s *Service) RefreshToken(ctx context.Context, refresh string) (*Token, error) {
	if strings.TrimSpace(refresh) == "" {
		return nil, &api.ValidationError{Field: "refresh_token"}
	}
	var token Token
	op := api.Operation{Gateway: api.POP, Type: "pdd.pop.auth.token.refresh", Wrapper: "pop_auth_token_refresh_response"}
	if err := s.client.Call(ctx, op, "", map[string]string{"refresh_token": refresh}, &token, &token.RequestID); err != nil {
		return nil, err
	}
	if token.RefreshToken == "" {
		token.RefreshToken = refresh
	}
	return validated(&token)
}

func validated(token *Token) (*Token, error) {
	if strings.TrimSpace(token.AccessToken) == "" {
		return nil, &api.DecodeError{Field: "access_token"}
	}
	return token, nil
}
