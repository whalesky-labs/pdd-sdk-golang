package message

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/whalesky-labs/pdd-sdk-golang/internal/signature"
)

const sample = `{"commandType":"Common","id":123,"sendTime":456,"message":{"type":"pdd_trade_TradeSuccess","mallID":7,"content":"{\"mall_id\":7,\"tid\":\"001\"}"}}`

func TestEventCatalog(t *testing.T) {
	raw, err := os.ReadFile("../resources/official.json")
	if err != nil {
		t.Fatal(err)
	}
	var docs struct {
		Messages map[string]struct{ Fields []struct{ ParamName string } }
	}
	if err := json.Unmarshal(raw, &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs.Messages) != 36 {
		t.Fatal("unexpected event count", len(docs.Messages))
	}
	for kind, doc := range docs.Messages {
		msg, err := Decode([]byte(strings.Replace(sample, TypeTradeSuccess, kind, 1)))
		if err != nil || msg.Event == nil {
			t.Fatalf("missing event %s: %v", kind, err)
		}
		typ := reflect.TypeOf(msg.Event).Elem()
		if typ.NumField() != len(doc.Fields) {
			t.Fatal("incomplete event", kind)
		}
		for i, f := range doc.Fields {
			if typ.Field(i).Tag.Get("json") != f.ParamName {
				t.Fatal("wrong field", kind, f.ParamName)
			}
		}
	}
	unknown, err := Decode([]byte(strings.Replace(sample, TypeTradeSuccess, "new_kind", 1)))
	if err != nil || unknown.Event != nil || string(unknown.Content) != `{"mall_id":7,"tid":"001"}` {
		t.Fatal("lost unknown message")
	}
	for _, bad := range []string{`{}`, `null`, strings.Replace(sample, `"mallID":7`, `"mallID":8`, 1), strings.Replace(sample, "Common", "Ack", 1)} {
		if _, err := Decode([]byte(bad)); !errors.Is(err, ErrInvalidMessage) {
			t.Fatal("accepted invalid event")
		}
	}
}

func TestListen(t *testing.T) {
	for _, command := range []string{"Ack", "Fail"} {
		t.Run(command, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			var attempts atomic.Int32
			replies := make(chan map[string]any, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				parts := strings.Split(r.URL.Path, "/")
				if len(parts) != 5 || parts[1] != "message" || parts[2] != "client" || parts[4] != signature.Message("client", parts[3], "secret") {
					http.Error(w, "invalid handshake", 403)
					return
				}
				upgrader := websocket.Upgrader{}
				conn, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				if attempts.Add(1) == 1 && command == "Ack" {
					return
				}
				conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				var heartbeat map[string]any
				if err := conn.ReadJSON(&heartbeat); err != nil || heartbeat["commandType"] != "HeartBeat" || heartbeat["version"] != "1.1.6" {
					t.Error("invalid heartbeat", err)
					return
				}
				if err := conn.WriteJSON(heartbeat); err != nil {
					t.Error(err)
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, []byte(sample)); err != nil {
					t.Error(err)
					return
				}
				var reply map[string]any
				if err := conn.ReadJSON(&reply); err != nil {
					t.Error(err)
					return
				}
				replies <- reply
				if command == "Ack" {
					cancel()
				}
			}))
			defer server.Close()
			c := New("client", "secret")
			c.endpoint = "ws" + strings.TrimPrefix(server.URL, "http")
			failed := errors.New("private handler error")
			err := c.Listen(ctx, func(ctx context.Context, m *Message) error {
				event, ok := m.Event.(*TradeSuccess)
				if !ok || event.Tid != "001" || event.MallID != "7" {
					t.Fatal("bad event")
				}
				if command == "Fail" {
					return failed
				}
				return nil
			})
			if command == "Ack" && (!errors.Is(err, context.Canceled) || attempts.Load() != 2) {
				t.Fatal("expected reconnect followed by cancellation", err)
			}
			if command == "Fail" && !errors.Is(err, failed) {
				t.Fatal("expected handler error", err)
			}
			select {
			case reply := <-replies:
				if reply["id"] != float64(123) || reply["sendTime"] != float64(456) || reply["mallID"] != float64(7) || reply["type"] != TypeTradeSuccess || reply["commandType"] != command {
					t.Fatal("incorrect reply", reply)
				}
				if command == "Fail" && reply["failReason"] != "handler failed" {
					t.Fatal("unexpected failure detail")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("missing reply")
			}
		})
	}
}
