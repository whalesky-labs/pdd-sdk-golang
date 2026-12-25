package pdd_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	pdd "github.com/whalesky-labs/pdd-sdk-golang"
	"github.com/whalesky-labs/pdd-sdk-golang/auth"
	"github.com/whalesky-labs/pdd-sdk-golang/services/goods"
	"github.com/whalesky-labs/pdd-sdk-golang/services/order"
	"github.com/whalesky-labs/pdd-sdk-golang/spi"
)

func TestOrder(t *testing.T) {
	c := client(func(r *http.Request) (*http.Response, error) {
		fields := readSigned(t, r, "")
		if fields["use_has_next"] != "false" || fields["trade_type"] != "0" {
			t.Fatal("explicit zero lost")
		}
		if _, ok := fields["page"]; ok {
			t.Fatal("absent page was transmitted")
		}
		return response(200, `{"request_id":17,"order_list_get_response":{"total_count":1,"order_list":[{"order_sn":"0001","group_order_id":"0002","item_list":[{"goods_id":12345678901234567890123}]}]}}`), nil
	})
	out, err := c.Order.ListGet(t.Context(), "token", &order.ListGetParams{StartConfirmAt: pdd.Ptr(int64(1720000000)), EndConfirmAt: pdd.Ptr(int64(1720003600)), TradeType: pdd.Ptr(int32(0)), UseHasNext: pdd.Ptr(false)})
	if err != nil || out.RequestID != "17" || out.TotalCount != 1 || len(out.OrderList) != 1 {
		t.Fatal(out, err)
	}
	item := out.OrderList[0]
	if item.OrderSN != "0001" || item.GroupOrderID != "0002" || len(item.ItemList) != 1 || item.ItemList[0].GoodsID != "12345678901234567890123" {
		t.Fatal("identifier lost precision")
	}
}

func TestERPCompatibility(t *testing.T) {
	for _, body := range []string{`{"success":true,"result":true}`, `{"erp_order_sync_response":{"success":true,"result":true}}`} {
		c := client(func(r *http.Request) (*http.Response, error) {
			fields := readSigned(t, r, "")
			if fields["logistics_id"] != "9" || fields["waybill_no"] != "SF123" {
				t.Fatal("incorrect ERP fields")
			}
			return response(200, body), nil
		})
		result, err := c.Order.ErpOrderSync(t.Context(), "token", syncParams())
		if err != nil || !result.Success || !result.Result {
			t.Fatal(result, err)
		}
	}
}

func TestRawEncoding(t *testing.T) {
	for _, form := range []bool{false, true} {
		var opts []pdd.Option
		if form {
			opts = append(opts, pdd.WithFormEncoding())
		}
		c := client(func(r *http.Request) (*http.Response, error) {
			fields := readSigned(t, r, "")
			_, empty := fields["empty"]
			_, absent := fields["absent"]
			if empty == form || absent || fields["items"] != `[{"id":9007199254740993}]` || fields["label"] != "中&+=" {
				t.Fatal("parameter encoding mismatch")
			}
			return response(200, `{"ok":true}`), nil
		}, opts...)
		raw, err := c.Raw(t.Context(), pdd.POP, "pdd.sample", "", map[string]any{"empty": "", "absent": nil, "items": []map[string]int64{{"id": 9007199254740993}}, "label": "中&+="})
		if err != nil || string(raw) != `{"ok":true}` {
			t.Fatal(err)
		}
	}
}

func TestAuth(t *testing.T) {
	c := client(func(r *http.Request) (*http.Response, error) {
		fields := readSigned(t, r, "")
		if _, ok := fields["access_token"]; ok {
			t.Fatal("unexpected access token")
		}
		switch fields["type"] {
		case "pdd.pop.auth.token.create":
			if fields["code"] != "auth-code" {
				t.Fatal("code lost")
			}
			return response(200, `{"pop_auth_token_create_response":{"owner_id":123,"access_token":"old","refresh_token":"refresh"}}`), nil
		case "pdd.pop.auth.token.refresh":
			if fields["refresh_token"] != "refresh" {
				t.Fatal("refresh token lost")
			}
			return response(200, `{"pop_auth_token_refresh_response":{"access_token":"new"}}`), nil
		default:
			t.Fatal("wrong auth endpoint")
			return nil, nil
		}
	})
	const callback = "https://example.org/auth?shop=demo&lang=zh"
	for _, channel := range []auth.Channel{auth.Merchant, auth.Mobile, auth.Ddk} {
		address, err := c.Auth.AuthorizeURL(channel, callback, "+&")
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(address)
		if err != nil || u.Query().Get("state") != "+&" || u.Query().Get("redirect_uri") != callback || u.Query().Get("client_id") != "client" {
			t.Fatal("invalid authorization URL")
		}
	}
	token, err := c.Auth.CreateTokenByCode(t.Context(), "auth-code")
	if err != nil || token.OwnerID != "123" {
		t.Fatal(err)
	}
	fresh, err := c.Auth.RefreshToken(t.Context(), token.RefreshToken)
	if err != nil || fresh.AccessToken != "new" || fresh.RefreshToken != "refresh" {
		t.Fatal("invalid refresh result", err)
	}
}

func TestLocalFailures(t *testing.T) {
	c := client(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })
	ctx := t.Context()
	_, reserved := c.Raw(ctx, pdd.POP, "pdd.test", "", map[string]any{"sign": "override"})
	_, missing := c.Order.ErpOrderSync(ctx, "token", &order.ErpOrderSyncParams{})
	_, upload := c.Goods.VideoUploadPart(ctx, "token", &goods.VideoUploadPartParams{})
	_, target := c.ArkDataTransfer.ErpOrderListGet(ctx, "token", "target", map[string]any{"target_client_id": "other"})
	for _, err := range []error{reserved, missing, upload, target} {
		var invalid *pdd.ValidationError
		if !errors.As(err, &invalid) {
			t.Fatal("expected validation error", err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Raw(canceled, pdd.POP, "pdd.test", "", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestResponseErrors(t *testing.T) {
	for _, test := range []struct {
		status int
		body   string
		target any
	}{
		{400, `{"error_response":{"error_code":42,"error_msg":"private","request_id":"trace"}}`, new(*pdd.APIError)},
		{503, "private", new(*pdd.HTTPError)},
		{200, `{"unknown":true}`, new(*pdd.DecodeError)},
		{200, `null`, new(*pdd.DecodeError)},
	} {
		c := client(func(*http.Request) (*http.Response, error) { return response(test.status, test.body), nil })
		_, err := c.Order.InformationGet(t.Context(), "token", &order.InformationGetParams{OrderSN: pdd.Ptr("123")})
		if !errors.As(err, test.target) || strings.Contains(err.Error(), "private") {
			t.Fatalf("unexpected error %v", err)
		}
		var apiErr *pdd.APIError
		if errors.As(err, &apiErr) && (apiErr.RequestID != "trace" || apiErr.Code != "42" || apiErr.Message != "private") {
			t.Fatal("incomplete platform error")
		}
	}
}

func TestARKSignature(t *testing.T) {
	c := pdd.NewClient("test-client", "test-secret")
	const valid = "B6C3D3C7120046D7E6815B2A7BF13BBD"
	for _, test := range []struct {
		body, sign string
		ok         bool
	}{
		{`{"id":1}`, valid, true}, {`{ "id":1}`, valid, false}, {`{"id":1}`, "", false},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
		r.Header.Set("pdd-sign", test.sign)
		body, err := c.SPI.Verify(r)
		if test.ok && (err != nil || string(body) != test.body) {
			t.Fatal("valid ARK request rejected", err)
		}
		if !test.ok && (!errors.Is(err, spi.ErrInvalidSignature) || body != nil) {
			t.Fatal("accepted invalid request")
		}
	}
}
