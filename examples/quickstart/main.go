// Run with go run ./examples/quickstart. The transport uses only local fixtures.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	pdd "github.com/whalesky-labs/pdd-sdk-golang"
	"github.com/whalesky-labs/pdd-sdk-golang/services/order"
)

func main() {
	ctx := context.Background()
	client := pdd.NewClient("demo-app", "demo-secret", pdd.WithHTTPClient(&http.Client{Transport: offline{}}))
	token, err := client.Auth.CreateTokenByCode(ctx, "demo-code")
	if err != nil {
		log.Fatal(err)
	}
	page, err := client.Order.ListGet(ctx, token.AccessToken, &order.ListGetParams{
		StartConfirmAt: pdd.Ptr(int64(1720000000)), EndConfirmAt: pdd.Ptr(int64(1720003600)),
		Page: pdd.Ptr(int32(1)), PageSize: pdd.Ptr(int32(50)),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("订单总数", page.TotalCount)
	for _, row := range page.OrderList {
		detail, err := client.Order.InformationGet(ctx, token.AccessToken, &order.InformationGetParams{OrderSN: &row.OrderSN})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("订单号", detail.OrderInfo.OrderSN, "请求 ID", detail.RequestID)
	}
}

type offline struct{}

func (offline) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	var fields map[string]string
	if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
		return nil, err
	}
	var body string
	switch fields["type"] {
	case "pdd.pop.auth.token.create":
		body = `{"pop_auth_token_create_response":{"access_token":"demo-token"}}`
	case "pdd.order.list.get":
		body = `{"order_list_get_response":{"total_count":1,"order_list":[{"order_sn":"240703-001"}]}}`
	case "pdd.order.information.get":
		body = `{"request_id":"demo-request","order_info_get_response":{"order_info":{"order_sn":"240703-001"}}}`
	default:
		return nil, fmt.Errorf("unknown API %q", fields["type"])
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}
