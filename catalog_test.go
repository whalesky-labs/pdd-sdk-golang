package pdd_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	pdd "github.com/whalesky-labs/pdd-sdk-golang"
	"github.com/whalesky-labs/pdd-sdk-golang/internal/signature"
	"github.com/whalesky-labs/pdd-sdk-golang/services/order"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	return f(r)
}
func client(f transport, opts ...pdd.Option) *pdd.Client {
	return pdd.NewClient("client", "secret", append(opts, pdd.WithHTTPClient(&http.Client{Transport: f}))...)
}
func response(status int, data string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data))}
}

func readSigned(t *testing.T, r *http.Request, fileField string) map[string]string {
	t.Helper()
	fields := map[string]string{}
	switch {
	case fileField != "":
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Fatal(err)
		}
		defer r.MultipartForm.RemoveAll()
		file, header, err := r.FormFile(fileField)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil || string(data) != "sample" || header.Filename != "upload.bin" {
			t.Fatal("wrong file")
		}
		for k, v := range r.MultipartForm.Value {
			fields[k] = v[0]
		}
	case r.Header.Get("Content-Type") == "application/x-www-form-urlencoded":
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		for k, v := range r.PostForm {
			fields[k] = v[0]
		}
	case r.Header.Get("Content-Type") == "application/json":
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("unexpected encoding")
	}
	sign := fields["sign"]
	delete(fields, "sign")
	if sign != signature.API("secret", fields) || fields["client_id"] != "client" || fields["data_type"] != "JSON" || fields["version"] != "V1" || fields["timestamp"] == "" {
		t.Fatal("invalid signed request")
	}
	return fields
}

// Exercise the entire documented surface through the same exported methods as callers.
func TestCatalog(t *testing.T) {
	index, err := os.ReadFile("docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile(`(?m)^\| (pdd\.[^ ]+) \| \[(\w+)\.(\w+)\]\(\.\./([^)]+)\) \| (\S+) \|`).FindAllStringSubmatch(string(index), -1)
	wrapper := regexp.MustCompile(`Wrapper: "([^"]*)"`)
	endpoints := map[string]string{"pop": "https://gw-api.pinduoduo.com/api/router", "ark": "https://ark-api.pinduoduo.com/ark/router", "file": "https://gw-upload.pinduoduo.com/api/upload"}
	seen := map[string]bool{}
	var constants, typed, raw, uploads int
	for _, row := range rows {
		key, group, method, path, gateway := row[1], row[2], row[3], row[4], row[5]
		if seen[key] {
			t.Fatal("duplicate API", key)
		}
		seen[key] = true
		t.Run(key, func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if gateway == "仅常量" {
				constants++
				if !strings.Contains(string(src), `const `+method+` = "`+key+`"`) {
					t.Fatal("missing constant")
				}
				return
			}
			isRaw := gateway == "ark（原始）"
			body := `{"request_id":"trace"}`
			if isRaw {
				gateway = "ark"
				raw++
			} else {
				typed++
				match := wrapper.FindStringSubmatch(string(src))
				if match == nil {
					t.Fatal("missing operation metadata")
				}
				if match[1] != "" {
					body = `{"request_id":"trace","` + match[1] + `":{}}`
				}
			}
			fileField := ""
			calls := 0
			c := client(func(r *http.Request) (*http.Response, error) {
				calls++
				fields := readSigned(t, r, fileField)
				if r.Method != "POST" || r.URL.String() != endpoints[gateway] || fields["type"] != key || fields["access_token"] != "token" {
					t.Fatal("wrong gateway or method")
				}
				if isRaw && fields["target_client_id"] != "target" {
					t.Fatal("missing ARK receiver")
				}
				return response(200, body), nil
			})
			service := reflect.ValueOf(c).Elem().FieldByName(group)
			if !service.IsValid() || service.IsNil() {
				t.Fatal("missing service")
			}
			fn := service.MethodByName(method)
			if !fn.IsValid() {
				t.Fatal("missing method")
			}
			args := []reflect.Value{reflect.ValueOf(t.Context()), reflect.ValueOf("token")}
			if isRaw {
				args = append(args, reflect.ValueOf("target"), reflect.ValueOf(map[string]any{}))
			} else {
				params := reflect.New(fn.Type().In(2).Elem())
				if key == "pdd.erp.order.sync" {
					params = reflect.ValueOf(syncParams())
				}
				for name, field := range map[string]string{"PartFile": "part_file", "File": "file"} {
					f := params.Elem().FieldByName(name)
					if f.IsValid() && f.Type() == reflect.TypeOf((*pdd.File)(nil)) {
						fileField = field
						uploads++
						f.Set(reflect.ValueOf(&pdd.File{Name: "upload.bin", Reader: strings.NewReader("sample")}))
					}
				}
				args = append(args, params)
			}
			out := fn.Call(args)
			if calls != 1 || !out[1].IsNil() || out[0].IsNil() {
				t.Fatal("unexpected result", out[1].Interface())
			}
			if isRaw {
				if string(out[0].Bytes()) != body {
					t.Fatal("raw envelope lost")
				}
			} else if out[0].Elem().FieldByName("RequestID").String() != "trace" {
				t.Fatal("request ID lost")
			}
		})
	}
	if typed != 436 || raw != 3 || constants != 12 || uploads != 12 {
		t.Fatalf("typed=%d raw=%d constants=%d uploads=%d", typed, raw, constants, uploads)
	}
}

func syncParams() *order.ErpOrderSyncParams {
	return &order.ErpOrderSyncParams{OrderSN: "240101-1", OrderState: 1, WaybillNo: "SF123", LogisticsID: 9}
}
