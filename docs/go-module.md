# 作为 Go 模块引用

从 0.3.1 起，正式模块路径是 `github.com/ai-npee/compare-figure/go`。模块位于仓库的 `go/` 子目录，对应 Git 标签为 `go/v0.3.1`；在 `go get`、`require` 和 import 中仍使用版本 `v0.3.1`，不要把 `go/` 放进版本号。

## 下游接入

当前固定的 doc-library 上游仍声明 `module doc-library`。Go 不继承依赖模块中的 `replace`，所以使用本模块的项目必须在自己的主模块中保留以下映射。已有这条指令的项目无需重复添加。

```bash
go mod edit -replace=doc-library=github.com/LingNc/doc-library@v0.0.0-20261129031546-b8c049afb1e0
go get github.com/ai-npee/compare-figure/go@v0.3.1
go mod tidy
```

下游的模块配置形如：

```go
require github.com/ai-npee/compare-figure/go v0.3.1

replace doc-library => github.com/LingNc/doc-library v0.0.0-20261129031546-b8c049afb1e0
```

实际 import 使用完整路径，例如：

```go
import (
    cf "github.com/ai-npee/compare-figure/go"
    "github.com/ai-npee/compare-figure/go/drawing"
    "github.com/ai-npee/compare-figure/go/documents"
    "github.com/ai-npee/compare-figure/go/luadraw"
    "github.com/ai-npee/compare-figure/go/measurement"
    "github.com/ai-npee/compare-figure/go/render"
)
```

根据实际使用保留需要的包。无需复制上游源码，也无需为 compare-figure 本身添加本机目录 `replace`。`compare-figure/1` 等 JSON 协议版本标识保持原值，它们不是 Go import 路径。

## 运行资源

Go module 下载只覆盖仓库 `go/` 子目录；仓库根的固定文档、提示词、Lua helper 和其他运行资源不在这个模块 ZIP 中。需要文档检索或绘图工具时，另准备完整 checkout 或源码 Skill 资源包，并通过相应 API 的资源根参数指向该资源树。不能将 Go module cache 当成完整 Skill 根。编译与 PDF 操作仍需真实可用的 Lua/TeX/Poppler 等宿主工具；模块路径迁移不改变这些要求。

## 标签与 Skill Release

- `go/v0.3.1` 是 Go 子模块的版本标签，`go list -m github.com/ai-npee/compare-figure/go@v0.3.1` 可查询它。
- 根目录 `v*` 标签用于源码 Skill 的自动 GitHub Release。此次仅发布 `go/v0.3.1`，不创建根目录 `v0.3.1` 标签，不触发 Skill Release。
- 该标签在合回已提交开发内容后的 `main` 上创建，包含此前已提交功能、0.3.1 bug 修复和模块路径迁移；仍未提交的 CLI、Web、桌面后续改动不属于该标签。
