package arkdatatransfer

import (
	"context"
	"encoding/json"
	"maps"
	"strings"

	"github.com/whalesky-labs/pdd-sdk-golang/internal/api"
)

func (s *Service) query(ctx context.Context, method, token, target string, params map[string]any) (json.RawMessage, error) {
	if strings.TrimSpace(token) == "" {
		return nil, &api.ValidationError{Field: "access_token"}
	}
	if _, exists := params["target_client_id"]; exists || strings.TrimSpace(target) == "" {
		return nil, &api.ValidationError{Field: "target_client_id"}
	}
	fields := map[string]any{"target_client_id": target}
	maps.Copy(fields, params)
	op := api.Operation{Type: method, Gateway: api.ARK}
	var raw json.RawMessage
	err := s.client.Call(ctx, op, token, fields, &raw, nil)
	return raw, err
}
