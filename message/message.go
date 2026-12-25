// Package message receives PDD push notifications over WebSocket.
package message

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/whalesky-labs/pdd-sdk-golang/types"
)

const maxFrame = 1 << 20

var ErrInvalidMessage = errors.New("pdd: invalid message")

// Message retains the original business object. Event holds a generated pointer for known types.
type Message struct {
	ID       int64
	Type     string
	MallID   types.ID
	SendTime int64
	Content  json.RawMessage
	Event    any
}

type envelope struct {
	ID       types.ID `json:"id"`
	Command  string   `json:"commandType"`
	SendTime types.ID `json:"sendTime"`
	Message  struct {
		Type    string   `json:"type"`
		MallID  types.ID `json:"mallID"`
		Content string   `json:"content"`
	} `json:"message"`
}

// Decode accepts a Common frame. An unrecognized event type remains available through Content.
func Decode(frame []byte) (*Message, error) {
	var env envelope
	if len(frame) > maxFrame || json.Unmarshal(frame, &env) != nil || env.Command != "Common" {
		return nil, ErrInvalidMessage
	}
	return env.decode()
}

func (e *envelope) decode() (*Message, error) {
	data := e.Message
	id, err := strconv.ParseInt(string(e.ID), 10, 64)
	if err != nil || id <= 0 || strings.TrimSpace(data.Type) == "" {
		return nil, ErrInvalidMessage
	}
	mall, err := strconv.ParseInt(string(data.MallID), 10, 64)
	if err != nil || mall <= 0 {
		return nil, ErrInvalidMessage
	}
	var sent int64
	if e.SendTime != "" {
		sent, err = strconv.ParseInt(string(e.SendTime), 10, 64)
		if err != nil || sent < 0 {
			return nil, ErrInvalidMessage
		}
	}
	content := bytes.TrimSpace([]byte(data.Content))
	var body struct {
		MallID types.ID `json:"mall_id"`
	}
	if len(content) == 0 || content[0] != '{' || json.Unmarshal(content, &body) != nil || (body.MallID != "" && body.MallID != data.MallID) {
		return nil, ErrInvalidMessage
	}
	event := eventFor(data.Type)
	if event != nil && json.Unmarshal(content, event) != nil {
		return nil, ErrInvalidMessage
	}
	return &Message{ID: id, Type: data.Type, MallID: data.MallID, SendTime: sent, Content: content, Event: event}, nil
}
