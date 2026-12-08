# 0.3.1 修复版

本版本收敛 bug 修复，并补齐 Go 模块引用所需的路径迁移。版本元数据固定为 `0.3.1`；2026-12-08 用户追加授权先将已提交开发内容合回 `main`，在 `main` 提交迁移并推送 `main` 和 `go/v0.3.1` 子模块标签，覆盖前一日仅本地提交的限制。此次不创建根目录 `v0.3.1` 标签或 Skill Release。CLI 中途消息、Web 后续功能和桌面工程继续保留在开发工作区，不纳入这次提交。

## 修复内容

- **指定行范围精读被截断**：原 `read` 即使指定 `start_line/end_line`，仍被文档库默认的 6000 字符正文预算从行中间切断。宿主现在为显式源码行范围提供默认 65536 字符预算；正数 `max_chars` 仍按用户指定值执行。`snippet_chars/line_chars` 属于摘要选项，不再使精读回落到 6000 字符。超过默认上限会明确报告截断并提示缩小行范围；库的默认 400 行上限及其提示继续保留。PDF、search 和主动 frequent 语义保持。
- **mixed 开场高频被单一来源占满**：开场摘要交替选择当前配置下各来源的真实高频记录，仍最多 8 条、每行 1024 字符、总 4096 字符，并保留显式更小预算。只读摘要不增加频次，不改变主动 frequent 的全局排序。单库和 mixed 的缓存仍按配置隔离，不迁移或伪造历史；某来源没有记录时不会凭空生成条目。
- **书稿图片引用在预检和上下文中识别不一致**：runner 选图和 drawing 的 image_context 补齐引用式 Markdown、折叠/快捷引用及 HTML img，保留普通本地链接、URL 编码、空格和相对路径的兼容。跳过围栏代码、行内代码、注释和脚本等伪引用，不下载远程图片；真实同名文件仍拒绝歧义。

- **会话压缩后预算提醒越界或覆盖消息**：压缩重建消息列表后，旧提醒索引可能超出新切片，或指向保留的工具结果。现在使用私有标记及边界检查确认提醒槽，失效时重新追加，避免 panic 和工具结果被覆盖。标记不进入模型请求，不引入 CLI 消息钩子。

## Go 模块迁移与验证（2026-12-08）

`main` 已快进合入开发分支此前已提交内容，再单独提交模块路径迁移。44 个 Go 文件的差异仅为 import 或 go.mod module 行；doc-library require/replace、go.sum 和 compare-figure/1 协议常量保持。未提交的新功能不进入主分支工作区。

干净主分支工作区的 `go test ./... -count=1`、`go vet ./...` 与原生 CLI build 全部通过（runner 320.934s、app 139.704s、documents 58.174s、drawing 125.098s、session 6.135s、web 0.123s）。独立下游主模块保留 doc-library replace 后，六包导入编译、真实相同图片比较及含 @code{alignment} 尾部的 7000+ 字符指定行精读均通过；发布前该下游验证使用隔离 main 源码作为 compare-figure 的临时替换，公开标签下载后的验证另记实际结果，不将本地替换称为公开下载证明。日志位于忽略的 build/module-release-0.3.1/。接入方法与资源边界见 [Go 模块引用](go-module.md)。

标签已从 GitHub Go module proxy 以 `v0.3.1` 下载，公开 ZIP 中 130 个 `go/` 文件与 `go/v0.3.1` 标签逐字节一致；代理清单给出的 module checksum 为 `h1:WDnktO3PBhX6TR8TWvTIcsDBFcEmCs4vXFJHxnRA0y4=`、go.mod checksum 为 `h1:EDCKeFktSLgNo5OANp4qSbYOguKsWg07vP6uQdGPcCM=`，并从 `sum.golang.org` transparency lookup 73094475 取得匹配记录。移除 compare-figure 本机 `replace` 后，独立 consumer 仍通过真实比较与长行读取回归。该代理到 doc-library 模块 ZIP 的本机缓存未完成 ziphash，因此 `go mod verify` 对那个既有依赖缓存项报错；这不影响 compare-figure 的公开 zip 下载 checksum 与 sumdb 记录，但本次不报告完整依赖树 `go mod verify` 通过。

从 Git 暂存树导出隔离源码快照，测试对象与提交内容一致；不会把未提交的新功能代码混入验证。回归使用本地 fixture、mock API 和真实宿主编译工具，不调用付费绘图模型，不改固定 vendor、私密配置或历史会话。

读取回归覆盖含 `@code{alignment}` 尾部的 7028 字符单行、14088 字符多行窗口、网关零值参数、摘要选项、显式 max_chars 和超上限截断。高频回归覆盖来源全局排名倾斜、来源无历史、跨配置缓存隔离、预算及被动不计频。图片回归覆盖 runner 真正的 check 与 drawing 邻图上下文。会话回归分别验证压缩后的提醒索引越界和仍在界内时误覆盖工具回执，两类场景均由纯脚本模型复现。

最终隔离快照验证通过：`go test ./... -count=1`（runner 298.430s、documents 58.158s、drawing 114.426s、app 131.077s、session 6.142s）、`go vet ./...`、原生 CLI build，以及 `go test -race ./session -count=1`（7.246s）。测试与日志保存在忽略的 `build/bugfix-v0.3.1-20261207/`，不进入提交。最终暂存源码逐字与已测试快照核验；其后的改动只补充本验证记录。未完成新功能未包含在快照内。
