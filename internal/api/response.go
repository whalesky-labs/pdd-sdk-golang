package api

import (
	"encoding/json"
	"strings"

	"github.com/whalesky-labs/pdd-sdk-golang/types"
)

type envelope struct {
	RequestID types.ID `json:"request_id"`
	Error     *struct {
		Code       types.ID `json:"error_code"`
		SubCode    types.ID `json:"sub_code"`
		Message    string   `json:"error_msg"`
		SubMessage string   `json:"sub_msg"`
		RequestID  types.ID `json:"request_id"`
	} `json:"error_response"`
}

func decode(status int, raw []byte, op Operation, result any, requestID *string) error {
	var env *envelope
	err := json.Unmarshal(raw, &env)
	if err == nil && env != nil && env.Error != nil {
		e := env.Error
		if e.RequestID == "" {
			e.RequestID = env.RequestID
		}
		return &APIError{Code: string(e.Code), SubCode: string(e.SubCode), Message: e.Message, SubMessage: e.SubMessage, RequestID: string(e.RequestID)}
	}
	if status < 200 || status >= 300 {
		return &HTTPError{StatusCode: status}
	}
	if err != nil || env == nil {
		return &DecodeError{Field: "envelope"}
	}
	if dst, ok := result.(*json.RawMessage); ok {
		*dst = raw
		return nil
	}
	if op.Type == "pdd.erp.order.sync" || op.Wrapper != "" {
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil {
			return &DecodeError{Field: "envelope"}
		}
		// This endpoint also appears with a wrapper in the PHP SDK fixtures.
		if op.Type == "pdd.erp.order.sync" && obj["erp_order_sync_response"] != nil {
			op.Wrapper = "erp_order_sync_response"
		}
		if op.Wrapper != "" {
			raw = obj[op.Wrapper]
			if len(raw) == 0 || string(raw) == "null" {
				return &DecodeError{Field: op.Wrapper}
			}
		}
	}
	if err := json.Unmarshal(raw, result); err != nil {
		field := "result"
		if e, ok := err.(*json.UnmarshalTypeError); ok && e.Field != "" {
			field += "." + strings.TrimSpace(e.Field)
		}
		return &DecodeError{Field: field}
	}
	*requestID = string(env.RequestID)
	return nil
}
