<p align="center">
  <a href="https://github.com/whalesky-labs"><img src="https://avatars.githubusercontent.com/u/277389313?s=200&amp;v=4" width="128" height="128" alt="whalesky-labs"></a>
</p>

<h1 align="center">拼多多开放平台 Go SDK</h1>

<p align="center">由 whalesky-labs 维护 · 多店铺授权、业务接口、WebSocket 消息与方舟验签</p>

<p align="center">
  <a href="https://github.com/whalesky-labs/pdd-sdk-golang/actions/workflows/ci.yml"><img src="https://github.com/whalesky-labs/pdd-sdk-golang/actions/workflows/ci.yml/badge.svg?branch=main" alt="构建与测试"></a>
  <a href="https://pkg.go.dev/github.com/whalesky-labs/pdd-sdk-golang"><img src="https://pkg.go.dev/badge/github.com/whalesky-labs/pdd-sdk-golang.svg" alt="Go Reference"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.24 及以上"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-0F766E" alt="MIT 许可证"></a>
</p>

[接口索引](docs/api.md) · [消息索引](docs/messages.md) · [离线示例](examples/quickstart/main.go) · [变更记录](CHANGELOG.md) · [维护指南](CONTRIBUTING.md)

SDK 提供 **38 个业务服务、436 个强类型方法、3 个方舟 ERP 原始查询方法和 36 种消息类型**。同一应用的多家店铺可以并发复用客户端，每次请求传入目标店铺的访问令牌。

## 快速开始

在仓库根目录执行 `make example`，即可用本地数据体验授权、查询订单列表和详情、解析交易消息。接入项目使用 Go 1.24 及以上版本。

```sh
go get github.com/whalesky-labs/pdd-sdk-golang
```

下面的示例同步 ERP 打单信息。`pdd.erp.order.sync` 要求订单号、打单状态、运单号和物流公司编码。调用方还需检查业务结果中的 `Success` 和 `Result`。

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"

    pdd "github.com/whalesky-labs/pdd-sdk-golang"
    "github.com/whalesky-labs/pdd-sdk-golang/services/order"
)

func main() {
    client := pdd.NewClient(os.Getenv("PDD_CLIENT_ID"), os.Getenv("PDD_CLIENT_SECRET"))
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    result, err := client.Order.ErpOrderSync(ctx, os.Getenv("PDD_ACCESS_TOKEN"), &order.ErpOrderSyncParams{
        OrderSN:     os.Getenv("PDD_ORDER_SN"),
        OrderState:  1,
        WaybillNo:   os.Getenv("PDD_WAYBILL_NO"),
        LogisticsID: 9, // 替换为实际物流公司编码
    })
    if err != nil {
        log.Print(err)
        return
    }
    fmt.Println(result.RequestID, result.Success, result.Result, result.ErrorCode)
}
```

## 授权与令牌

从 `github.com/whalesky-labs/pdd-sdk-golang/auth` 导入授权渠道。`auth.Merchant`、`auth.Ddk` 和 `auth.Mobile` 分别对应商家、多多客和移动端。

1. 用 `client.Auth.AuthorizeURL(auth.Merchant, redirectURI, state)` 构建授权地址。应用生成并保存随机 `state`，收到回调后先校验它。
2. 用 `client.Auth.CreateTokenByCode(ctx, code)` 交换令牌，按应用和店铺保存 `OwnerID`、`AccessToken`、`RefreshToken` 和到期时间。
3. 到期前用 `client.Auth.RefreshToken(ctx, refreshToken)` 刷新，并保存返回的新令牌。并发刷新由业务方按店铺协调。

## 从 PHP SDK 迁移

在[接口索引](docs/api.md)搜索完整的 `pdd.*` 名称，点击方法查看请求参数和结果字段。Go 方法会按网关签名并解析响应，`RequestID` 可用于排查请求。

- 默认使用官方 Java SDK 的 JSON 字符串参数格式。`pdd.WithFormEncoding()` 使用 PHP 兼容的表单编码并跳过空字符串。
- 可选标量用指针区分缺省和零值。例如 `TradeType: pdd.Ptr(int32(0))`、`UseHasNext: pdd.Ptr(false)`。字段是否必填、权限和取值范围以对应接口文档为准。
- `pdd.ID` 以字符串保留标识符，可以接收 JSON 整数和字符串。文件参数使用 `&pdd.File{Name: name, Reader: reader}`，文件和分片从 `Reader` 流式读取，调用方负责关闭文件。
- 扩展请求可使用 `client.Raw(ctx, pdd.POP, method, token, params)`，`params` 类型为 `map[string]any`。返回值保留完整 JSON 响应。可选网关为 `pdd.POP`、`pdd.ARK`、`pdd.FILE`，上传文件请使用对应的强类型方法。
- 默认 HTTP 超时为 12 秒，支持 `pdd.WithTimeout` 和 `pdd.WithHTTPClient`。每次调用发送一次请求，写入操作的重试和幂等由调用方控制。

使用 `errors.As` 匹配 `*pdd.ValidationError`、`*pdd.TransportError`、`*pdd.HTTPError`、`*pdd.APIError` 和 `*pdd.DecodeError`。平台错误可读取 `Code`、`SubCode`、`RequestID`、`Message` 与 `SubMessage`。使用 `errors.Is` 检查上下文取消和超时。

## 消息推送

应用开通订阅并获得店铺授权后，调用 `client.Messages.Listen(ctx, handler)`。处理函数签名为 `func(context.Context, *message.Message) error`。`msg.Event` 可以断言为 `*message.TradeSuccess` 等具体类型，未知类型的原始内容保留在 `msg.Content`。参见[消息解析示例](examples/message/main.go)。

处理函数应在事务提交或可靠入队后返回 `nil`，客户端随即发送 `Ack`。处理失败时返回错误，客户端发送 `Fail` 并结束监听。连接中断会触发带退避的重连，取消上下文会停止监听。业务方应按店铺和事件业务键处理重复投递。

## 方舟 ERP

商家自研系统可通过 `client.ArkDataTransfer` 的 `ErpOrderListGet`、`ErpOubListGet`、`ErpRefundListGet` 查询订单、出库单和售后单。三个方法都接收 `ctx, accessToken, targetClientID, params`。接收方 ERP 应用 ID 单独传入，业务字段使用 `map[string]any`，结果为 `json.RawMessage`。

ERP 服务端在读取请求体前调用 `body, err := client.SPI.Verify(r)`。SDK 读取 HTTP 请求头 `pdd-sign`，校验原始请求体，验签成功后返回原始字节供业务层解析。请求体上限为 32 MiB。

## 数据来源与覆盖范围

接口索引合并 Java SDK 1.26.97 的 436 个业务接口、官方公开目录的 310 个接口和 PHP SDK 的 287 个接口，按 API 名去重后共 451 项。436 个强类型方法包含 359 个 POP、59 个 ARK 和 18 个 FILE 方法。Java 业务模型之外的 15 项中，3 项提供方舟原始查询，其余 12 项标为「仅常量」，调用方向和字段待核实。接口可用性取决于当前应用权限。

测试使用模拟 HTTP 响应和本地 WebSocket 服务。真实授权、上传、消息投递和方舟业务字段需在对应应用环境联调。

[开发者文档](https://open.pinduoduo.com/application/document/browse) · [API 文档](https://open.pinduoduo.com/application/document/api) · [消息文档](https://open.pinduoduo.com/application/document/message) · [方舟接入指南](https://open.pinduoduo.com/application/document/browse?idStr=1E4B7F919EC480E8) · [方舟签名与验签](https://open.pinduoduo.com/application/document/browse?idStr=88C7EEF6BFCB1D13)
