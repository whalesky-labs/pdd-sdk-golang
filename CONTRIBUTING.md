# 维护指南

## 本地检查

使用 Go 1.24 及以上版本、Python 3.9 及以上版本和 Make。首次下载 Go 模块需要网络。下面的检查使用本地接口快照和测试数据。

```sh
make check-generated
make check
make example
python3 -B -m unittest discover -s scripts
python3 scripts/release_changelog.py check
```

`make check` 依次检查模块依赖、格式、构建、`go vet` 和竞态测试。`catalog_test.go` 从索引逐个调用公开方法，消息测试使用本机 WebSocket 服务。接口数量或消息类型变化时，核对来源和差异后更新相应测试计数及 README。

## 更新接口

- `resources/java.json` 记录官方 Java 源码包版本、网关以及模型字段。每个 API 的值依次为网关、请求模型和响应模型。空字符串键代表顶层类，字段按名称、Java 类型和注释排列。
- `resources/official.json` 记录开放平台的 API 目录、消息目录与字段。`make sync` 使用 curl 刷新公开数据，完成后执行 `make generate`。
- `resources/php.json` 保存 PHP SDK 的 API 名称、分类映射和已核实的必填字段。

导入新版 Java SDK 时，将 `SDK_SOURCE` 指向解压目录或单个 `pop-sdk-*-all-sources.jar`。生成器核对请求与响应配对、网关、参数序列化键和令牌刷新模型。修改生成规则请编辑 `cmd/sdkgen/main.py`。

```sh
make generate SDK_SOURCE=/path/to/pop-sdk
make check-generated SDK_SOURCE=/path/to/pop-sdk
make check-generated
make check
make example
```

`make generate` 默认使用仓库快照。生成结果包括 `client_gen.go`、服务方法、消息类型、源版本和文档索引。请同时提交快照和生成结果，原始下载包可放在本地 `.upstream/`。

## 变更记录

每次提交功能或维护改动时，在 [CHANGELOG.md](CHANGELOG.md) 的 `[Unreleased]` 下新增或完善一条单行摘要。使用新增、优化、修复、变更、安全、废弃或移除作为三级标题。暂存改动后用 `make changelog-check` 检查，`make release-notes TAG=v0.1.0` 可以在本地预览版本正文。

分支推送和拉取请求会检查提交摘要、已发布版本归档和两个 Go 版本的测试。推送符合模块路径的 `v0.x.y` 或 `v1.x.y` 标签后，发布工作流会复用 CI，在通过后使用标签对应的变更记录创建 GitHub Release，再用全新项目验证模块安装。带预发布后缀的标签会生成预发布版本。

发布后，在下一次提交前运行 `make changelog-sync`。命令通过已登录的 GitHub CLI 读取发布记录，按 UTC 日期归档版本，并保留后续新增的条目。
