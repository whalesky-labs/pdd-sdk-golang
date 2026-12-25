package message

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/whalesky-labs/pdd-sdk-golang/internal/signature"
)

// Handler returns nil after durable processing. A failure sends Fail and ends Listen.
type Handler func(context.Context, *Message) error

type Client struct {
	id, secret, endpoint string
	interval, timeout    time.Duration
}

func New(id, secret string) *Client {
	return &Client{id: id, secret: secret, endpoint: "wss://message-api.pinduoduo.com", interval: 5 * time.Second, timeout: 3 * time.Minute}
}

var errDisconnected = errors.New("pdd: message connection interrupted")
var ErrRejected = errors.New("pdd: message connection rejected")

// Listen reconnects after transport failures with bounded backoff. Business handlers must be idempotent.
func (c *Client) Listen(ctx context.Context, handle Handler) error {
	if c == nil || ctx == nil || handle == nil || strings.TrimSpace(c.id) == "" || strings.TrimSpace(c.secret) == "" {
		return errors.New("pdd: invalid message configuration")
	}
	delay := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := c.session(ctx, handle)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != errDisconnected {
			return err
		}
		if time.Since(started) > time.Minute {
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay/2 + rand.N(delay/2)):
		}
		delay = min(30*time.Second, delay*2)
	}
	return ctx.Err()
}

func (c *Client) session(ctx context.Context, handle Handler) error {
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	address := c.endpoint + "/message/" + url.PathEscape(c.id) + "/" + stamp + "/" + signature.Message(c.id, stamp, c.secret)
	d := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, resp, err := d.DialContext(ctx, address, nil)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
			if resp.StatusCode < 500 && resp.StatusCode != 429 {
				return ErrRejected
			}
		}
		return errDisconnected
	}
	conn.SetReadLimit(maxFrame)
	session, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(session, func() { conn.Close() })
	defer func() { stop(); cancel(); conn.Close() }()
	var mu sync.Mutex
	send := func(frame any) error {
		mu.Lock()
		defer mu.Unlock()
		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if conn.WriteJSON(frame) != nil {
			return errDisconnected
		}
		return nil
	}
	go func() {
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		for {
			now := time.Now().UnixMilli()
			if send(map[string]any{"id": now, "time": now, "commandType": "HeartBeat", "version": "1.1.6"}) != nil {
				cancel()
				return
			}
			select {
			case <-ticker.C:
			case <-session.Done():
				return
			}
		}
	}()
	conn.SetReadDeadline(time.Now().Add(c.timeout))
	for {
		kind, raw, err := conn.ReadMessage()
		if err != nil {
			return errDisconnected
		}
		var env envelope
		if kind != websocket.TextMessage || json.Unmarshal(raw, &env) != nil {
			return ErrInvalidMessage
		}
		switch env.Command {
		case "HeartBeat":
			conn.SetReadDeadline(time.Now().Add(c.timeout))
		case "Ack":
			continue
		case "Fail":
			return ErrRejected
		case "Common":
			msg, err := env.decode()
			if err != nil {
				return err
			}
			mall, _ := strconv.ParseInt(string(msg.MallID), 10, 64)
			ack := map[string]any{"id": msg.ID, "type": msg.Type, "mallID": mall, "commandType": "Ack", "sendTime": nil}
			if env.SendTime != "" {
				ack["sendTime"] = msg.SendTime
			}
			handlerErr := handle(session, msg)
			if handlerErr != nil {
				ack["commandType"] = "Fail"
				ack["failReason"] = "handler failed"
			}
			ack["time"] = time.Now().UnixMilli()
			sendErr := send(ack)
			if handlerErr != nil {
				return handlerErr
			}
			if sendErr != nil {
				return sendErr
			}
		default:
			return ErrInvalidMessage
		}
	}
}
