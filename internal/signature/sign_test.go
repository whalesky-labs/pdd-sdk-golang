package signature

import "testing"

func TestGatewayPHPVector(t *testing.T) {
	fields := map[string]string{
		"client_id": "test-client", "data_type": "JSON", "logistics_id": "9",
		"order_sn": "240101-1", "order_state": "1", "timestamp": "1720000000",
		"type": "pdd.erp.order.sync", "version": "V1", "waybill_no": "SF123",
	}
	if got := API("test-secret", fields); got != "CC0F30530BBAC3FD67608391D61E370C" {
		t.Fatalf("PHP signature mismatch: %s", got)
	}
}

func TestMessageSignature(t *testing.T) {
	if got := Message("client", "1720000000000", "secret"); got != "MGMyYWEzMjdjYTkyZjRkZWU4ZGYwMmVjOWMzZDIzNjk=" {
		t.Fatalf("unexpected message signature %s", got)
	}
}
