// Decode an offline Common frame. A live client passes the same Message to its handler.
package main

import (
	"fmt"
	"log"

	"github.com/whalesky-labs/pdd-sdk-golang/message"
)

func main() {
	frame := []byte(`{"commandType":"Common","id":123,"message":{"type":"pdd_trade_TradeSuccess","mallID":7,"content":"{\"mall_id\":7,\"tid\":\"240703-001\"}"}}`)
	msg, err := message.Decode(frame)
	if err != nil {
		log.Fatal(err)
	}
	switch event := msg.Event.(type) {
	case *message.TradeSuccess:
		fmt.Println("交易成功，店铺", event.MallID, "订单号", event.Tid)
	default:
		fmt.Println("其他消息", msg.Type)
	}
}
