# Web 控制台与跨平台路线设计

状态：Phase 1 本地最小控制台已实现；Go helper 与 Vue 前端已接通图片上传、配置、执行、取消/恢复、状态事件和产物。未创建发布标签、未推送；完整转录、导入发现及跨平台封装仍属后续阶段。

> 2026-12-02 方向更新：采用本地优先（local-first）。先做浏览器 Web，再做 Windows/macOS/Linux/Android 多平台；服务器模式最后实现。会话、交互历史、用户配置和导出选择默认留在用户端；远程服务只在用户明确启用时承担文档检索、编译等能力。AI API 默认在用户端，不把密钥自动发送给远程服务器。

> 模型回退顺序：`message/claude-haiku-5-5` → `new-api/deepseek-v4.1-flash-c` → `response/gpt-6-luna` → `response/gpt-6.1-sol-c`。若某路由不可用，按顺序回退；不擅自替换成未授权路由。

## 1. 范围与分阶段

### Phase 0（已完成）

已完成架构、接口、威胁模型、构建矩阵和 Git/发布规则确认；不改旧会话、私密配置、固定 vendor 或 compare-figure 算法。

### Phase 1（当前，2026-12-03）

- Go `go/web` 与 `serve` 子命令已建立本地 HTTP helper：token/Origin/Host 校验、固定本地配置路径及递归脱敏/CAS/0600、独立 run workspace、持久事件/SSE补发、受控 artifact ID。
- 后端工作树已加入受控图片上传（opaque asset_id）、真实 runner 创建、`cancel`/`resume` 与运行摘要；同时保留 `{ label }` 的 legacy register-only 路径。`serve` 启动报告 `runner_execution=true`。Vue 前端现已接入上传、白名单运行参数、取消/恢复、SSE 与轮询兜底，并在任务详情显示结果、错误与 artifact；无资产仍明确走登记-only 路径，不把登记状态当作绘图任务正在执行。
- `web/` Vue3/TS/Vite 控制台已实现任务登记、事件分页/SSE 流、artifact 按需预览，以及 runner 配置编辑：`GET/PUT /api/v1/config` 的 revision CAS、`[redacted]` 密钥只写、留空保持/显式清除、JSON 高级编辑；配置路径仍由 `serve --config` 固定。`pnpm typecheck`、`pnpm build` 与真实 helper + 预览代理 + headless Chromium 冒烟已通过（无模型调用）。
- dev/preview 服务器绑定 `127.0.0.1`；代理改写 Host、移除 Origin/Referer 并把 `Sec-Fetch-Site` 规范为 `same-origin`，避免把绕过 Origin 检查的代理暴露到局域网。helper 不实现 CORS，浏览器设置里的绝对地址只适用于页面与 helper 同源部署。
- `serve --web-root <web/dist>` 已支持固定构建目录的同源静态托管：只提供 index 与白名单 assets，拒绝源码目录、目录列举和符号链接逃逸，静态页公开而 API 仍需 Bearer；不嵌入构建物到 Git。`serve --listen` 默认仅回环；用户追加授权显式 `0.0.0.0`/`::` wildcard 监听，启动 JSON 输出 `network_warning` 提醒 helper 暴露本地执行、配置和产物能力，建议防火墙限制。通配监听下浏览器必须使用输出的 `ui_url` 实际 host，API Bearer 与 Host/Origin 校验不变。Phase 1 已覆盖本地 runner 生命周期与前端真实任务接线；仍需完成导入/发现、对比结果深度查看和桌面/Android阶段。

- Vue 3 + TypeScript + Vite 响应式界面。
- 浏览器端保存会话、交互历史、任务元数据、用户配置和导出选择；IndexedDB 保存结构化状态，大文件/图片使用浏览器文件句柄或用户选择的目录，不默认上传。
- 推荐默认由本地 Go helper 代理 AI API：浏览器不直接接触 API key，避免 CORS、双 loop 和双重计费；“浏览器直连模型”只作为用户显式开启的高级模式，并在界面标出密钥/CORS风险。
- Go helper 复用 `runner.Run`、`drawing.Harness`、`ProcessRequest` 和 `session`，负责本地文件、编译、比较、文档操作及必要的模型请求代理。浏览器也可在纯 API 模式直接调用用户配置的模型端点，但需处理 CORS/密钥暴露提示。
- 任务：拖入原图、Markdown/HTML/CSV 导入与发现、候选图选择、drawing mode/API 设置、任务列表、取消/恢复、会话消息插入、工具交互、比较结果和差异图查看。
- 传输：本地 HTTP JSON + SSE；先推送完整消息、工具完成、状态、指标和交付事件。逐 token 转发另列后续工作，因为当前 Client 会完整读取响应后再解析 SSE。

### Phase 2：Windows/macOS/Linux/Android 本地多平台

- 优先评估 Tauri 2：复用 Vue Web，桌面端通过 Go sidecar/本地 helper 运行完整能力。
- Android 先复用同一前端和本地会话模型；本地执行 Lua/TeX/Poppler/Asymptote 需要单独的运行时移植和资源体积评估，不把桌面二进制假设为 Android 可用。
- 每个平台都要独立验证文件选择、会话持久化、导出、编译工具发现和取消行为。

### Phase 3：服务器模式

- 服务器只提供用户明确授权的文档检索、编译、比较等能力；会话、交互历史、模型配置和导出选择仍默认保存在用户端。
- 远程任务使用 capability token、明确的 workspace/artifact ID 和可审计操作；不把浏览器会话数据库或 API key 默认同步到服务端。
- 若选择远程 AI，请求位置必须由用户显式切换；可信服务器与不可信多用户沙箱分开设计，后者需要低权限 worker、资源限制和网络隔离后才能宣称安全。

## 1.5 pi-go 会话层候选

pi-go 只作为会话编排候选，不直接替换现有 `session`/`runner` 核心。应先做适配层 POC：

- 将现有 `session.Message`、tool call、tool result、checkpoint 和媒体引用映射到 pi-go 的会话事件模型；
- 保留 `run.json`、`session.jsonl`、`result.json` 的恢复和接受态规则，避免历史会话被重写；
- 浏览器端持久化事件和导出选择由 Web 层负责，pi-go 不获得密钥或任意文件权限；
- pi-go 适配失败或路由不可用时，退回现有 Go session，不改变生产绘图算法；
- 评估结论：pi-go 当前不立即加入正式 `go.mod`，也不作为浏览器会话存储或远程能力端。浏览器 IndexedDB/OPFS 才是多端会话正式存储；现有 Go `session`/`runner` 继续保证 JSONL、checkpoint、接受态无密钥恢复。未来若需要，只在本地 Go helper 的 agent-loop adapter 做独立 POC，外部库不得直接写生产 JSONL；POC 需用 mock provider 和固定 SSE fixture 验证三协议、取消、工具批次、中断恢复和旧会话兼容。
- Android 第一版已确定：本地会话与控制界面，重型编译能力暂通过用户显式选择的远程执行端提供；不要求本地全离线 Lua/TeX 工具链。
- pi-go 候选已指定为 `OrdalieTech/pigo`，但不立即接入。先按仓库已有静态评估结论保留现有 Go session；若未来 POC，仅做 loop adapter 离线影子验证，不替换浏览器会话存储、生产 Transcript、runner 或 accepted recovery。
- 模型配置默认由网页表单交给本机 Go helper 保存到用户本地配置文件（权限受限）；也支持“仅本次运行、不落盘”。用户不需要手动编辑文件，但文件仍可备份/迁移。浏览器直连模型保留为高级模式，并明确 CORS 与前端密钥风险。
- 服务器模式按个人/可信环境设计，不引入复杂账号体系：每个浏览器自行保存 API 配置并发起模型请求，服务器不保存 API key、不运行完整模型会话；服务器只承担用户明确提交的 docs/compile/compare 等能力。匿名访问仍使用短期 capability token、workspace/artifact ID、来源根限制和资源配额，不能视为公共不可信多租户沙箱。

## 2. 后端边界

新增 `go/web` 包和 `serve` 子命令，不能把现有 `tools --jsonl` 长驻进程直接暴露为 HTTP。每个任务创建独立 workspace，后台 goroutine 使用独立 context；HTTP 请求断开不自动取消模型任务，取消必须显式调用。

建议路由：

```text
GET  /api/v1/environment
GET  /api/v1/config/schema
GET  /api/v1/runs
POST /api/v1/runs
GET  /api/v1/runs/{id}
POST /api/v1/runs/{id}/resume
POST /api/v1/runs/{id}/cancel
GET  /api/v1/sessions/{id}/events?after=N
GET  /api/v1/sessions/{id}/events/stream?after=N
POST /api/v1/sessions/{id}/messages
POST /api/v1/sessions/{id}/tools
GET  /api/v1/sessions/{id}/artifacts/{artifactID}
POST /api/v1/import/markdown
POST /api/v1/import/csv
POST /api/v1/discover/images
POST /api/v1/compare
```

HTTP 外壳使用独立版本，例如 `compare-figure-web/1`；业务 payload 继续保留现有 `compare-figure/1`、`compare-figure-tools/1` 和 runner result 结构，不静默改旧协议。

SSE 事件：

```json
{"version":"compare-figure-web/1","session_id":"...","seq":42,"type":"tool.completed","payload":{}}
```

事件必须在磁盘转录成功后投递；慢客户端使用有界队列，断线后通过 `after` 补发。历史查看使用只读 JSONL parser，不调用会追加 `TOOL INTERRUPTED` 的 `Transcript.Load`。

## 3. 安全模型

### 默认 localhost

- 默认绑定 `127.0.0.1`。
- 每次服务启动生成随机访问 token；浏览器由同源页面携带 token。
- 严格 Origin 检查、请求体/上传大小限制、SSE 连接限制。
- API 不接受任意绝对路径；以 session/artifact ID 映射到受控 workspace。
- 所有导入和 artifact 下载检查根目录、符号链接和路径规范化。

### 可信服务器模式

服务器共享只允许显式配置开启，并至少需要：

- 用户/访问 token 隔离；配置、API key、任务和 artifact 按用户分区。
- 任务并发配额、CPU/内存/磁盘/超时限制。
- worker 使用低权限账户/独立工作目录，环境变量白名单，默认禁止外网访问。
- Lua/TeX/Asymptote 编译进程组可取消并回收；不能把普通 HTTP handler 当作安全沙箱。
- 审计任务创建、恢复、取消、下载和消息插入事件。

在 worker 隔离完成前，不宣称可安全服务不可信用户。

## 4. 任务与会话状态

每个 run 继续使用 `run.json`、`session.jsonl`、`result.json`。服务层额外维护任务索引（job id、状态、owner、workspace、created/updated、cancel/resume state），索引损坏时以 run 文件为准重建。

状态建议：`queued`、`running`、`waiting_input`、`accepted`、`failed`、`cancelled`、`resumable`。

恢复必须复用现有输入指纹、参考图哈希、drawing mode 和接受态规则；不同输入或模式禁止混用。已接受结果优先无 API 交付。任务页面展示每轮 metrics，而不是只读取最新 metrics。

## 5. 导入与发现

- Markdown 支持普通本地链接、URL 编码、`../`（仍必须位于绑定根内），并显示候选来源和行号。
- 发现流程允许自动发现当前目录引用该图的 Markdown，也允许导入 Markdown 后列出全部图片候选，再选择加入任务。
- CSV 支持 `sizes.csv`/`size.csv`、BOM、注释和相对路径匹配；CSV 内容哈希必须加入任务指纹，避免尺寸相同但元数据变化时错误复用。
- 绝对路径、HTML `<img>`、reference-style 等格式若支持，必须统一执行根目录安全检查；不应因为格式兼容而扩大可读范围。
- 外链默认不抓取、不缓存。

## 6. 比较结果展示

界面展示原图、候选图、overlay、差异图、PDF 和源文件，并显示 overlap、尺寸偏差、pass、uncertain、warnings、测量来源和每轮指标。

必须明确提示：compare 指标经过 alpha flatten、软墨阈值、候选重采样、居中补白和多尺度位移搜索；它衡量图形重叠/尺寸，不证明文字语义、拓扑或数学等价。

## 7. Git 与发布

现有 `v0.3.0` 指向 07b98b0；当前 HEAD 为 265f4c4，包含标签后的稳定修复。建议用户确认后：

```text
web-console-base-20261202  当前 HEAD 的内部基线标签
web-console               Web 开发分支
```

`v0.3.1` 只有在确认版本内容、更新 VERSION/metadata、完成本地检查并明确允许推送后才创建和推送；本方案阶段不擅自发布。

发布仍遵循“普通 push/PR 不触发 CI，v* 标签触发 Release；CI 需手动触发”的现有规则。

## 8. 第一阶段验收门槛

- 两任务输出完全隔离；同 workspace 冲突可见且不覆盖。
- 断线重连、`after` 补历史、半写 JSONL 尾行读取不破坏历史。
- 取消后任务可恢复；HTTP 断开不误取消。
- 工具错误、`pass:false`、任务失败三者区分。
- accepted 任务无密钥交付。
- artifact、Markdown、CSV、符号链接越界拒绝。
- 服务器模式验证 token、owner 隔离、配额和 worker 进程回收。
- Vue 响应式布局覆盖窄屏；桌面壳另行验收，不把浏览器验收等同四平台原生运行。

## 9. 待用户确认

1. 服务器是否只面向可信用户，还是必须支持不可信用户；后者决定是否先实现低权限 worker。
2. `v0.3.1` 是仅本地基线还是正式推送 Release；正式发布前不得创建标签。
3. 是否接受 Android 第一版只做远程控制端。
