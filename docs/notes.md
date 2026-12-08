# 开发记录

## 0.3.1 Go 模块引用（2026-12-08）

用户追加授权让 0.3.1 可被下游引用，并要求先合回原 main 分支再发布，覆盖前一日只做本地提交的限制。已在隔离 main 工作区快进合入此前已提交的开发分支，模块迁移仅在 main 提交，推送 main 和子模块标签。模块路径改为 github.com/ai-npee/compare-figure/go，内部 import 同步迁移；协议 compare-figure/1 保持。doc-library 的固定 require/replace 保留，下游主模块需自行声明相同 replace。版本使用子目录标签 go/v0.3.1，不触发仅匹配根 v* 的 Skill Release。迁移只对已提交源码做 import/module 变换，暂停的 CLI/Web/桌面功能不混入；接入与资源边界见 [Go 模块引用](go-module.md)。

模块迁移提交 `8e453ab` 和子目录标签 `go/v0.3.1` 已推送。干净 main 全仓 Go test/vet/CLI build 通过；公开镜像下载的 130 个模块文件与标签逐字节一致，默认开启 sumdb 且 lookup 73094475 匹配。下游移除 compare-figure 本机 replace 后六包导入、真实比较和长行精读通过。额外 `go mod verify` 对既有 doc-library 替换依赖报 `missing ziphash`，未宣称完整依赖树 verify 通过；详细结果见 [0.3.1 修复记录](release-0.3.1.md)。

## 0.3.1 本地 bug 修复（2026-12-07）

按最新要求暂停新功能开发，只固定源码行范围读取、mixed 开场高频、书稿图片兼容与会话压缩后预算提醒旧索引修复；未完成的 CLI/Web/桌面改动保留在工作区，不纳入本次提交。使用待提交 Git 树的独立源码快照做回归，避免未提交代码影响验收。详细根因、预算、缓存及验证边界见 [0.3.1 修复记录](release-0.3.1.md)。VERSION 与 SKILL metadata 同步 0.3.1，仅本地提交，不推送、不打标签、不调用付费模型。最终隔离快照全仓Go test/vet/CLI build和session race均通过（runner298.430s、documents58.158s、session race7.246s）；最终暂存源码与已测试快照逐字一致，日志仅build/bugfix-v0.3.1-20261207。

## 本地 Web Phase 1（2026-12-03，实施中）

在 `web-console-design` 分支新增 `serve` 与 `go/web`：loopback HTTP/Bearer、Host/Origin 检查、固定本地配置路径的递归脱敏与 revision CAS、原子私有写入、独立运行 workspace、持久事件/SSE 重放和 opaque artifact。新增真实解码的受限图片资产上传，白名单任务输入经过真实 runner check 后在本地后台运行；支持单活跃任务、显式取消、同输入续跑和 shutdown 取消等待。legacy label-only 登记仍标记 unconfigured。事件目前仅 helper 状态摘要，不是完整生产模型转录。

后端已通过 web race、serve race、app 全包及 vet；真实 HTTP/runner 无密钥试验确认上传大于 1 MiB 图片、后台失败、同 workspace 恢复和优雅退出，无付费模型请求。审查发现的登记到执行绑定间取消窗口、续跑旧 artifact 索引及环境绝对路径脱敏均已修复，并增加启动前取消不调用 runner、取消后禁止 StartRun、shutdown 等待预检、旧 artifact 失效及路径脱敏回归。主线再次运行 web 全包 race（1.641s）与 web/app vet 通过；子代理 app 全包 race 178.228s 通过。

Vue/TypeScript 控制台已接通 fetch Bearer/SSE、上传/创建/取消/恢复、任务结果、artifact blob 预览及配置 CAS 编辑。替身 runner 的真实浏览器端到端完成上传→取消→恢复→accepted→产物展示，配置 CAS 冲突/重读/key 替换通过；390px 无横向溢出、页面异常为空。主线已实际查看移动端截图，并复跑类型检查与46模块生产构建；状态流移除后端不支持的 waiting_input 阶段。浏览器验收使用替身，不称真实付费模型绘图通过。本轮不改 runner/session/生产算法、固定 vendor、真实私密配置和旧会话；不推送、不打标签，VERSION 保持 0.3.0。



## 同源 helper UI 托管与局部位图嵌入（2026-12-03，实施中）

`serve --web-root <web/dist>` 可选托管已构建控制台。仅公开 index/白名单静态资源，API 仍需 Bearer；Host/Origin/Sec-Fetch 校验共用，os.Root 防逃逸，不提供目录索引或源码目录，不新增依赖、不把构建物纳入 Git。启动文档见 `web/README.md`。

新增 `crop_image`，只允许从当前参考图按百分比框裁剪小区域；固定保存在 `media/embedded/`，输出可移植相对路径与 manifest。模型提示明确只能嵌入局部、禁止整图替代矢量重绘。`submitted.tex` 用相对 `\includegraphics` 资产并带 graphicx；结果恒有 `contains_raster` 与 `embedded_images`，warning 明确非纯矢量。Web 只从结果白名单注册通过路径/哈希验证的已引用裁剪，不扫描/发布原图或未使用资产，artifact 对外不返回绝对路径。已完成离线裁剪/LaTeX与LuaDraw重编测试；全仓集成回归仍在运行，未调用付费模型、未推送/打标签。

用户只要求重测一张，选图11.86（2379318b），沿用现有私有模型配置及原输入，LuaDraw3.7/Responses/gpt-6.1-sol，输出新session-publications-20261129。已重建限流测试入口，使用正式公开doclibb8c049a与配对配置。主线唯一模型job c525退出0，正常submit一次；最终重叠59.563857%、尺寸偏差9.959388%，accepted_as_is=false、uncertain=false、warnings=[]。上一轮同图67.957350%/5.961875%，这次未改善绘图匹配，保留全部旧结果。图11.87仅被模型作为上下文查看，没有启动绘图任务。

实际28工具调用含7次document_search（3search/3read/1frequent），5回执带text_match源码行/PDF页双定位；例如Dlabel3d源码L410–483对应PDF101，球体选项L517–562对应PDF102/103。初始综合query仍有PDF主结果加源码链接，不能称每次query都source优先；只在查询内容能由源码保留时归并。一次compile失败由模型修改后恢复，后续3compile成功；1次请求触发API429，限流入口90s退避后成功。最终成图实际查看，PDF单页18矢量对象/0位图；submitted.tex单独复制到隔离输入目录用正式CLI/LuaLaTeX重编成功，无额外模型。864个旧会话与vendor文件哈希不变；全部图稿/日志/证据仅忽略runs及build/single-figure-test-20261129，不改配置/核心、未推送。

## PDF与源码重复归并及双位置（2026-11-29）

用户明确要求同一内容在PDF/TeX中只显示一条，并能对应源码行与PDF页。通用实现放doc-library（本地b8c049a，含前置扫描修复9147b7a），Source.publications显式配对同一出版物的pdf/sourceglobs；倒排长token连续片段、全配对来源唯一性及足够PDF块覆盖建立method:text_match，非SyncTeX。混合search先归并再分页/预算，source正文为主、related附物理页及可选bbox；显式PDFread/view仍PDF主结果并回链源码，多页逐页保留，不因常见API名强配。不完整加载有警告时停用关联；PDF独有的查询词仍保留，归并保留较高相关性，实际source段计频一次，关联不持久化；被动frequent不为此额外提取PDF。宿主related展示仅JSON可选字段兼容，查询21字段不扩充。

最终core全仓test/vet、核心race、CLIbuild与diffcheck通过。宿主本地临时modfile最终documents23.451s/app120.219s/distribution2.040s/runner245.906s及全仓vet通过；实际LuaDraw八例通过：原query前五均source附8个PDF位置；Dandelin源码156–210↔物理156，说明212–224↔157，法文代码跨150/151；PDFscope主类型、bbox开关、limit1分页均保持。view157实际图已看（图43与说明同页），source-first搜索附图bboxoff/on同983×1354，关闭metadata不丢render。匿名PDF套件验证归并/计频/修改失效/PDF独有词/同文复制歧义/noPoppler源码；单元补globbasename、literalprefix过滤、多个source反查、最大score、quota不完整、v1/v2位置投影。首次host因隔离资源缺SKILL标识而失败已补fixture；首次core PDF反查无related暴露首章节提前return，修复聚合后实际重跑通过，不掩盖失败。

独立源码包导出735项原始SHA/size已核验，候选包使用3份新YAML及固定远程模块路径（不放本机replace），先用本地文件模块代理验证未发布固定提交；该候选代理检查不等于GitHub/sumdb已发布。随后用户明确允许推送并完成接入，doclib9147b7a/b8c049a已推现有origin/main并确认远端；正式固定v0.0.0-20261129031546-b8c049afb1e0，go.sum记录公开下载h1:G6aAlyRWcspqctl9v+95vUhYU06MJNTZV9a3QJXKeZw=，默认sum.golang.org实际校验成功（lookup72456642）。53模块文件与Git逐字一致；前期gitarchive候选ZIP因归档结构不同h1不同但所有53文件内容相同，正式只用公开模块h1。三来源YAML配对已启用并生产重建，正式documents40.460s/app113.525s/distribution0.284s及全仓vet通过；实际生产与独立正式源码包双向read/search/Asyread全部通过，正式735项清单和配置校验、离线独立build成功。未推宿主、未打标签/Release。653vendor SHA不变，无会话改写或绘图模型重跑，所有临时配置/程序/缓存/预览仅忽略build/publication-integration-20261129。

## 混合文档检索机制与扫描竞态（2026-11-29）

按用户要求直接核对马同学图11.86新会话：session.jsonl16/17为2026-11-28 21:55:39对luadraw_graph3d.lua的grep请求，失败路径却是根目录.AGENTS.md.*.tmpdir。图11.87无相同报错。根因是doc-library在过滤具体doc前从整个source root遍历目录，遇到并发消失的临时目录直接传播ENOENT，并非TeX/Lua不支持。独立库新增walkScoped限制范围并仅容忍子项ErrNotExist，root失效、权限及I/O错误保留，原allowlist/符号链接/缓存身份不变。核心回归/race/vet及全仓test/vet/CLIbuild通过；宿主仅临时modfile接入documents24.514s/app93.039s及vet/build通过。正式go.mod仍固定公开232d27c，此次源码修复未推送、未改变正式依赖或生产CLI；修复联调程序在build/query-mechanics-20261129。

现有正式程序和修复联调版的原grep、TeX156–210源码read、PDF125页read及原query混合search均成功：35grep行、单段55行源码、PDF19块、两TeX(score4)+三PDF(score3)。源码原文保留x*x及(a+5)*L符号，摘要只压缩空白。证据build/query-mechanics-20261129及patched子目录。README/检索说明补充：PDF由Poppler bbox-layout提取文字和物理页位置，源码直接UTF-8读取；关键词评分非embedding，无PDF/源码优先，同分按路径等排序；去重仅同文档同位置，无跨PDF/TeX及英法文对应关系，不存在预埋SyncTeX。模型仍21按需字段，用doc目录可限定源码；独立API/CLI还支持kinds/extensions。用户子代理偏好Luna或Atria，本轮Luna修复，主线核验；未重跑绘图/修改历史会话和固定vendor。

## 两图归档旧会话后全新重绘（2026-11-28）

用户明确要求11.86/11.87两旧session改名session-1并重画。主线核查两目标未存在后精确重命名，旧60/50文件SHA逐字不变；新session不复制旧checkpoint，原模型gpt-6.1-sol/Responses/私有配置/输入保持，当前12工具包含document_note，沿用串行请求限流。两新run均exit0/ok/submitted/api_contactedtrue，LuaDraw3.7/LuaLaTeX，各正常一次submit且accepted_as_is=false、uncertain=false、warnings=[]。新重叠分别67.957350%/65.135599%，尺寸偏差5.961875%/5.971449%；并非两者都优于旧版本，旧分数只属于session-1。

新PDF/内嵌Lua的独立TeX/Lua均已交付，两实际运行预览均查看。第一PDF经结构检查为21vector/0bitmap，单独复制TeX到隔离输入目录后无模型重编通过。第二额外隔离重编和结构统计最初因命令服务ENOSPC未执行；2026-11-29用户告知空间恢复后已补齐：第二TeX单独复制到隔离目录，由正式CLI/LuaLaTeX无模型重编成功（exit0），最终PDF单页/126vector/0bitmap，直接从PDF渲染的预览已实际查看；两旧session-1共110文件SHA再次完全一致。旧会话、原书及固定vendor内容未改。全部产物和私有日志仅runs/build，未推送运行数据。


## 共享经验文档由doc-library管理

用户授权模型保存可复用经验，并可查看和修订所有贡献者的文档、删除过时或错误方法。通用能力落在doc-library：Source.notes_dir显式授权源根内Markdown，Library.Note与CLI note提供create/list/read/update/delete/restore，原只读Request/schema不扩充。SHA revision在修改/删除/恢复时校验，来源目录锁跨进程/不同缓存目录生效，原子替换保留硬链接原件，历史和删除墓碑留在不参与检索的.history；可恢复删除不等于物理擦除缓存。保存不加频，后续查询扫描变化，旧频次按内容校验隐藏。

compare-figure只新增document_note薄封装，8字段只action必填，查询仍21可选字段。Harness12工具、agent-tool派发、共享workflow和Skill说明已同步；luadraw/asymptote各在Skill根knowledge下写入，对应YAML归原source，mixed明确来源，latex默认只读。Asy配置同样以包根为root，文档路径随之加vendor/asymptote-3.16前缀。运行经验与历史不提交或公共导出，导出时保留目标目录经验；新安装首次写入自动建目录。

本地验收：doclib全仓test/vet及LinuxCLI构建、核心race2.875s/Windows核心测试交叉编译（未Windows实跑）通过；host documents/drawing/app/distribution完整通过，两个实例共享修改、过期版本拒绝、增删改对检索/频次立即可见、CLI派发、导出清单不含knowledge且保留目标经验均有回归。全仓临时依赖回归test/vet/build亦通过（runner255.158s）。随后用户本轮明确允许推送并完成接入，doclib公开232d27c已固定remote pseudo v0.0.0-20261128105755-232d27c81bf4；正式CLI构建、documents22.530s/app83.913s/distribution0.455s与全仓vet通过。公共sum服务返回其连接GitHub失败的404，本次direct下载并将47个模块文件与公开Git提交逐字核对、h1写入go.sum；不宣称sumdb核验成功。未调用模型、未改官方vendor/既有会话。独立正式导出734文件SHA/size全吻合，无knowledge清单项，export/go使用公开固定依赖/GOPROXYoff独立构建成功。导出CLI两工作区共享create/list/read/update、旧revision拒绝、delete/读取删除正文/restore、每次后续search反映变化和frequent排除已删及归档内容均通过，证据build/notes-public-validation/validation-report.json；无模型/TeX运行。

## LuaDraw 官方与补充文档统一来源

按用户要求撤销独立luadraw-notes来源，改为配置层同一luadraw索引：root设为包根，include仅vendor/luadraw-3.7/luadraw/**与docs/luadraw-surface-rendering.md，exclude跳过.git/build/runs/dist/.deps/dev/go/scripts目录遍历。无需修改doc-library核心或增加宿主source别名，Asymptote仍独立。source可省略；显式luadraw可查官方和经验，两者参与同来源缓存、高频累计和排序。结果doc统一真实包根相对路径，后续read/view使用返回值。由于root和文档身份变化，采用新缓存namespace/entryID并首次重建，不删除旧数据或把旧计数冒充已迁移。

已更新SKILL/模型source描述/mixed策略/检索说明，官方与项目补充仍可通过文件路径辨别，未改vendor。配置fixture验证search/read/find/list/grep以及frequency重开同ID/命中/排序；白名单外docs/config/secret/runtime与同前缀vendor目录不可索引/导航/读取。旧notes来源报unknown，无配置fallback仍旧官方doc路径。documents完整21.880s、真实官方与补充241文件/暖240hits0miss、Asy/mixed与vet/build均通过。测试仅本地文档工具，无模型请求或旧会话改写。

## 模型文档工具恢复稀疏参数

用户再次指出原需求仅精简输出，但新模型调用充满空字段。git/真实转录追溯：fea71ed（2026-11-25 12:09:30+08）从原手工20字段模型定义改用公共库完整request27+legacyflat4=31；31874cd（11-27 21:16:23）升级紧凑输出依赖后新增include_bbox/output_version成33；e68e63a仅移除flat变29，并未解决接口过宽。旧双环会话31字段schema却实际frequent仅4字段；新两图改Responses后首个document_search在11-28 01:33:35填33字段，删flat后仍填29。转录原始_response_items与tool_calls参数字符串相等，本地decode没有补字段。Responses wire从657d23f起重建函数工具而丢strict，缺省也未明确false；服务端内部归一化未直接观察，不能把全部填默认归咎网关。

修复：模型Definition改21字段白名单（具体见检索接口完整表），不再暴露out_dir/dpi/passive/inline_images/output_version/kinds/extensions/match或旧flat；CLI/Execute保留完整兼容，公共doc-library不变。fallback直接复用模型Definition，不维护第二份不一致schema。include_bbox可省略，宿主通常默认关闭，输出继续默认v2。Responses wire缺省strict:false，显式true/false保留，parameters不改required/type/null。提示词明确只填本次用到的参数，不再要求模型选择输出协议。测试用真实httptest抓三协议requestbody与稀疏4字段functioncall，原arguments逐字不变；四字段search/frequent实际执行通过且无cache/namespace/bbox噪声；原legacy裁剪及显式混用拒绝继续通过。documents24.474s/session6.122s/drawing.003s/runnerprompts.121s、相关vet与正式CLI构建成功，未重跑付费模型、未改历史会话。

## 两张配对 LuaDraw 自动重绘完成

图11.86与图11.87分别建立独立本地run，沿用gpt-6.1-sol，通过Responses协议和请求间隔串行执行，最终退出码均0。正式result确认各一次正常submit，重叠71.498639%/57.023110%，物理墨迹尺寸偏差0.408975%/0.487711%，accepted_as_is=false、warnings=[]，保留uncertain=true。主线逐张实际查看最终预览，单页PDF分别14/245矢量绘图对象、无嵌入位图；最终TeX分别只复制到隔离输入目录后用正式CLI/LuaLaTeX无模型重编成功。第一张保留上开口后侧交线的可见性疑点；第二张按原印刷图作示意，高度参数0.85/-0.4不代表精确球柱相交体。可编辑Lua和自包含TeX同时留存。原书、旧实验及旧会话不改，私有run、原始图片及真实配置不入库。

## Responses 文档工具裁剪字段兼容

图11.86/11.87新LuaDraw任务使用的网关现仅支持Responses，新run改协议后成功请求；单账号还触发了明确的requests-per-minute超限，私有临时入口节流串行，不提交端点或凭证。真实转录发现模型将工具schema可选字段填默认，document_search把新region与legacy四flat同时传入，所有文档查询都被严格互斥校验拒绝。根因是模型定义同时展示等价裁剪参数。现只从documents.Definition移除主动追加的四flat，fallback也改为canonical region；Execute与旧CLI仍接受flat，用户真正混用时继续拒绝，不清除历史错误或放宽公共doc-library契约。提示词明确region对象；保留原会话系统消息，恢复时采用更新工具定义。documents全包22.392s、drawing定义专项0.003s、runner提示词0.114s和相关vet通过；正式CLI用./cmd/compare-figure重建并实际执行help，paced入口单独构建。真实恢复后五次文档查询/读取已成功返回官方p.101–102的Dsphere等正文，原冲突未再发生；此证据不代表两图已完成。

## README 双环重绘效果展示

用户明确指定两个环的原始位图与最后调整好的最佳图作为首页示例，不需来源书籍或图号说明。README在简介之后直接嵌入assets/showcase/two-tori.svg，并提供同版PDF链接；版面是原始位图→compare-figure与Agent调用工具流程→最终矢量图。右侧选用解析裁切并保留可见红交线的最终PDF，不回退旧BSP或无红线控制，也不将输出PDF截图作为矢量展示。生成入口后来按用户建议改为XeLaTeX（fontspec/Noto Sans CJK）排版PDF，再用pdftocairo -svg转换，最终PDF 87,990B，子集字体、1张原位图及2294矢量绘图对象；SVG 1,065,256B，1张内嵌图像及2384路径，无外部图片/字体引用或脚本。原右图PDF无栅格对象，排版仅去除页白边并等比嵌入；不重新描绘图形。修正了最初Droid字体不含拉丁字母造成方框，以及上/下trim坐标转换问题。主线实际查看最终PDF预览与Chromium1200×580 SVG截图，中文/Agent/LuaDraw/PDF和中点均正常，左右图、红线、箭头完整。README链接与资源白名单检查通过；本轮仅首页素材和生成脚本，不改Go运行逻辑。展示只授权两份组合SVG/PDF公开，不额外提交原始JPG、会话、密钥或实验日志，其他运行产物继续忽略；.gitignore只为该展示PDF加例外。不改运行代码/vendor/接受稿，不重跑模型，未将首页宣传素材加入运行Skill导出。

## 紧凑检索输出、可选区域与准确续页

用户确认前述输出提案后，doc-library实现Config.Output(version/include_bbox)与Request.output_version/可选IncludeBBox。独立库与CLI仍默认v1；显式v2去顶层Text镜像、常规cache、点坐标/页尺寸以及PDF块索引wire，结果正文只在results中出现一次。开启区域仅附bbox_pct，source/doc/page或源码行始终保留。Go Response保留内部Text/Cache/PDF块索引供宿主操作，status/index仍可看缓存。位置投影放在裁图和频次记录之后，关闭bbox不禁用内部几何。Output从缓存身份排除并用旧Config形状精确序列化，旧namespace/key/频次继续共用。统一真实候选collector修复预算早停缺next_offset以及末页恰好limit虚报，snippet截断与结果续页分开；只返回实际项计频，lookahead不计频。已知routine二进制跳过可隐藏，提取失败/无OCR/损坏缓存等警告保留。

本项目New保持签名并委托NewWithOutput，读取来源YAML后合并启动OutputSettings；宿主默认v2，显式YAML1保留，NewConfig沿核心default1。runner docs.output不补假false，原样进入options.doc_output，开场frequent、Harness定义和工具执行同源。单次include_bbox显式false能关闭startuptrue，null/省略继承，output_version0继承；CLI两bool写法、JSON/JSONL/envelope都有回归。模型formatter保留出处、source逐行编号、频次ID，去hash/point/页尺寸/PDF伪行号，只按可用区域出单一pct。标准分页/截断合并成各一条footer，未知warning不丢。app保tools/1外壳、output_version整数标文档协议；v2不重新注入text/cache/provenance或document_images重复数组。配置示例、SKILL、CLI说明及两完整system模板同步；不改已存历史会话。

doc-library核心/CLI全仓test/vet、核心race、Linux与Windows交叉构建通过（Windows未实跑）。主线实际官方PDF同3命中正文一致，v1 2091bytes→v2 878bytes，此例减少58%，不称通用压缩率；bbox关闭/开启自动图同444×92，pct区域图348×24已看对应文字，覆盖/继承及共享cache通过。用户明确批准把已验收ce677c8推送现有doc-library上游，不授权标签或Release；本项目正式固定remote pseudo v0.0.0-20261127125450-ce677c8064e7并下载校验，不用相邻replace。正式构建与app83.438s/documents21.677s/distribution0.265s、全仓vet通过，app含可移动源码包独立构建。host临时联调中原2断言（旧短语和诊断cache默认）已修并专项五包全通过，drawing完整59.820s通过；不把临时modfile当正式包证据。真实验收数据与最终生产包验证保存在忽略build/output-validation。本轮无付费模型请求、不动固定vendor或用户书图。

## 曲面经验参考与声明式文档来源

eb9原图局部网格坑洼调查及方法对照只在本地隔离目录完成，未修改原接受稿/vendor；同单环面Dfacet比Dscene3d网格干净，但双环面直接Dmixfacet有整facet阶梯。用户指出上游Discussion #353作者的解析裁切方案，实际尝试cutfacet2按另一环面的隐式方程裁外侧patch再Dmixfacet，固定原geometry/view/grid/size/width改善局部坑洼与交界，红线经有限采样可见性筛选；不是严格Boolean或通用精确隐藏线证明。已整理正式docs/luadraw-surface-rendering.md，明确项目补充身份、方法适用条件、连续f每边最多一次过零、实体并集外表面语义及whole+zoom验证，不复制书图/运行转录/完整场景专用程序。

用户要求经验必须在document_search中被检索，并偏好调节doc-library引用源而非改代码写死。最终方案：标准Config YAML放docs/document-sources/{luadraw,mixed,asymptote}.yaml；官方来源根原样保留，补充source=luadraw-notes以docs为根、include仅经验md。documents.New通用加载每mode YAML并调用NewConfig，source路径/配置cache相对文件目录、显式cache参数优先，未知字段/多YAML文档/无效配置报错，缺文件回官方兼容。独立legacy目录不误挂祖先配置，canonical包内旧vendor根可定位同包配置。source及sources保持精确筛选，不做luadraw→notes暗扩展；省略source默认查全部已配置来源。自动/工具/独立CLI共用此入口，配置初始化后不自动热重载。未来修改资料应改YAML与文档，不为经验文件再加Go特判；分发新增资源仍应同步资源导出清单。

曾试写死notes和family扩展的临时实现已完全撤掉，未入提交。doc-library核心/固定remote pin未改。SKILL/README/检索说明与mixed策略提示词同步明确来源和精读参数。经验md与三份YAML加入源码Skill清单，导出包全部732文件SHA实核；实际用包内resource-root搜索Dscene3d 网格 毛刺首条luadraw-notes，并按source/doc读到cutfacet2双返回值示例，source=luadraw精确查找不含项目参考。相关测试：documents完整20.945s及vet/build成功、通用配置fixture严格解析/搬移/缓存优先/白名单与来源隔离、distribution0.187s、runner提示词/高频专项0.016s；luadraw兼容包此前72.292s通过。没有模型调用或重跑书图。

另用户提出检索输出杂乱与bbox可选：审查确认同一矩形points/pct重复显示、模型每次读到cachehash，独立JSON还Text/Results正文镜像。默认保留source/doc/page或源码行、bbox_pct opt-in、启动默认加单次可选bool覆盖的提案写在独立doc-library/docs/output-design.md；当前格式/API不变，include_bbox尚未实现。隐藏输出不免除PDF bbox提取/段落合并，纯输出设置不可隔离cache；机器v1兼容与分页预算早停问题需在真正实现时一并处理。

## 文档目录建议与运行中新媒体查看

用户在manual-figure-5.3-asy报告两问题。document_search read给asymptote.texi而真实文件doc/asymptote.texi，旧missingPathError仅取list前5项，恰为顶层LICENSE/README等，遗漏doc/与examples/目录。现沿用上游filtered list，预算32并目录优先，错误明确只是有限建议并给list doc参数，模型工具doc字段强调source根相对路径/无跨请求cd/先find再read。工具七模式search/read/view/list/find/grep/frequent；list确实返回文件及文件夹(kind=directory,路径尾/)，非递归默认直接子项，空/全被过滤目录不索引。read若给doc与行范围，不会因query存在而自动修正路径或语义定位。实际CLI list根7项含两目录，find找到doc/asymptote.texi，read9800-9803成功；该段是unitbox相关而非query所写projection，说明应先search/grep找真实行。新增缺路径提示包含非空目录测试，documents完整test20.892s/vet/build成功。未改独立doc-library源或依赖。

另viewer里file://media/027dac0d58d67f8a07a2d985.jfif与e6b6fcc6715ad46240b9f2fb.png实际存在，后者main直接看图确认。首选目录时walkDirectory的索引未含运行后新增文件，旧observer缺记录直接误报未找到，重选会话只读JSONL不重扫；不是Asy编译失败或PNG/JFIF损坏。现在视口触发loadMediaRef，从选中session的parentHandle精确getDirectoryHandle/getFileHandle(create:false)发现缺项，不entries整目录重扫、不轮询、不预读其他图片。mediaPath拒绝..、abs、其他scheme等，pending按generation+完整sessionpath去重，每await后generation校验，切session/root途中不更新索引/Filecache/URL/DOM，URL回收与懒渲染保留。识别(tool_call_id=...)和(call id)图像回执，把图片归到对应工具不再多余user行。新消息仍手动刷新/重选，无自动文件监听；旧浏览器页面需重新加载脚本。

Viewer子任务559ae314-33a0-4fa0-8f21-4b86d6a93aa7已freeze，三locale Node回归通过，新增scan后文件/目录、同名跨session、空MIME、精确读/去重、missing终态、安全和目录/handle/getFile期间session及root切换测试。真实Chromium file://加载真实5.3会话和media，通过注入只读FS handle适配器（不是系统目录选择器自动化），故意初扫隐藏两个目标再重选/滚动，8/8引用图naturalWidth>0，两目标1280×1175/900×826。初读仅JSONL两次0媒体，8媒体各1次、未引用original.jpg0读，entries始终root/media共2次，精确handle4调用全create:false，空MIME也解码，missing/异常/远程请求均0。证据runs/viewer-late-media-validation/browser-result.json与预览，main已实际看截图。首轮浏览器测试误把未引用original当第9张，修正按JSONL真实8引用并断言original不读后通过，未修改真实会话或调用模型。

## 图片引用目录优先与高频摘要扩容

用户要求开场高频摘要从总2048/每行256扩大为总4096/每行1024、8条不变，runner默认和硬上限及documents.FrequentSnippet两层同步更新，仍尊重显式小预算，仍被动不计频。最多8条受总4096预算限制，不保证每条都达到1024或每次都显示8条。主动document_search frequent的每行默认仍为256，可显式传line_chars1024；文档区分自动摘要与主动工具，避免未修改上游却声称工具默认也变更。

图5.3报错源于启动选图能按Markdown目录定位images/...，旧view_image却总先剥images/并拼images-dir，传入上级目录便找错。用户最终确认默认应使用选中原图所在目录，images-dir只作为回退。自动run在复制reference到media前保留真实原图目录；模型看同目录其他图可直接用裸文件名，Markdown目录作为额外根，显式images-dir最后回退。完整源Markdown经同一个parseMarkdownImages/resolveMarkdownImage建立已存在的本地引用映射，普通链接/其他目录/百分号编码/明确../引用也能查看；不允许模型任意越出图片根，不下载远程图片。半自动tool入口同样传入这组根与引用映射；根重叠递归搜索按实际路径去重，真实重名继续提示。新行为不改输入指纹算法、原会话文本或参考书稿。

最终验证：新的source目录优先/Markdown原引用/其他目录映射/URL编码上层引用测试通过；runner235.837s与documents21.103s回归通过，相关vet/build成功，最终Markdown映射/被动摘要专项0.004s通过。公开tool以用户图5.3真实资料、保留原来宽images-dir，原图完整引用/裸名以及同目录另一图完整引用/裸名四次均生成看图图像，证据runs/image-reference-validation/result.json，无API请求、不改旧session。半自动持久工具绑定/MarkdownCSV入口与可搬移源码导出专项app1.508s、distribution0.190s通过；文档链接和diffcheck通过。尝试全drawing时宿主TeX缺standalone.cls导致真实编译子测试失败，未因此修改环境或宣称全仓通过。新增测试最初误删辅助函数声明、漏建嵌套夹具目录，均已修复并重新执行；图片路径回归也检出原images/前缀拼接遗漏，已修复后真实图验收。默认程序已重建，未调用付费模型、未改私有配置、未重打已有发布标签。

## 配置发现与Agent入口

用户指出Agent总不知道已有配置且默认读取位置说明缺失。核实旧LoadConfig空路径只返回空对象、run只读显式--config，SKILL仅让复制example，未规定先发现再问模型信息。新增runner.ResolveConfigPath：显式--config/JSONconfig > COMPARE_FIGURE_CONFIG > cwd runner.yaml/yml/json > Skill资源根同名，选择第一份、不合并，不扫描父目录/HOME、不自动混入runner.local.*；后者可显式/env选取，none禁用发现。不存在的显式/env路径、非文件和已选坏语法均报错。统一Run处理覆盖CLI/JSON/tools.run，run --environment继承同规则及显式mode优先，独立compile/docs/compare/tool/environment不读取。相对路径仍按进程cwd，任务原图/Markdown与输出目录仍显式传。--check报告config_path而不输出配置正文、不调用模型、不验证密钥连通性。SKILL起始要求Agent先查现有配置，不重复问model/URL/key；README/install/usage/example和新docs/configuration.md同步，指南随源码Skill导出，保留用户预算128/131072/256000/300dpi，不改真实配置。

验证：新优先级/none/坏路径/语法测试与真实Run --check继承latex PASS24.991s；runner/app/distribution完整回归PASS254.336s/83.269s/1.745s，相关vet与build成功，最终run --environment显式mode+坏路径专项PASS0.009s；文档链接和工作流语法、diffcheck通过。导出728文件全部manifestSHA成功，新指南/配置发现实现/Skill正文/示例与源码一致，无私有配置；从解压包独立Go构建，另一cwd自带runner.yaml自动继承latex的公开CLI实跑成功，证据build/config-discovery-validation/result.json。导出第一次因PATH旧Go尝试离线下载失败，改用现有Go1.25.11后通过；自检原误要求规范化Skill frontmatter逐字相同，修正为正文原样+manifestSHA后通过，无产品错误被隐藏。全部临时脱敏配置，无真实模型或密钥输出，本轮仅本地实现及构建，不覆盖已发布v0.3.0。

## 发布策略：标签自动打包，CI手动运行

用户认为无需每次提交运行CI，要求仅推送标签时自动Release。ci.yml已移除push/PR/workflow_call，仅保留workflow_dispatch手动完整检查；release.yml移除复用CI的checks job与needs依赖，继续保留v*标签触发、标签与VERSION一致校验、源码ZIP导出、SHA256校验及Release附件发布。测试仍可在本地或GitHub手动运行。既有v0.3.0已由07b98b0成功发布，Release运行45571780693成功，源码ZIP和.sha256均已上传；新策略只影响后续提交/标签，不移动或重写已有Release。

## 提示词规范化与查看器离线公式

用户指出新增Asymptote提示词在Go中简化拼接，缺少原LuaDraw user的Context围栏和完整工作流；要求以LuaDraw为参照补齐规范，并让viewer支持美元/双美元及反斜线圆括号/方括号数学分隔符。当前go/runner/prompt.go统一DrawingPrompts接口，非Lua模式由各库policy与共享完整system组成，LuaDraw保留完整system约束，四mode共用原user模板路径及完整任务/尺寸/预算/Context围栏/文档到提交顺序。库特定语法、Asy静态3D与TeX引擎/中文前导、native无专用手册和mixed自由择库均明确；没有再在Go中维护简化长提示词。提醒、后续视觉复核和修正反馈也移为文件。所有运行模板用途、变量与加载规则见docs/prompt-guide.md。

用户另明确同意删除两份不再运行的旧latex_figure.system/user模板，已删除；仍运行的latex_figurecheck.system/user原文及SHA保留。此直接用户要求覆盖先前“四原模板本地保留”的约定；docs/upstream.json保留历史来源哈希并标记移除，不能把新模板冒充逐字上游。模板替换采用单次非递归处理，Context/环境中保留占位符字面量；围栏长度大于内部最长反引号串，viewer匹配类型和长度。正常新会话使用新模板；旧会话续跑保留原system/user，只保留一个system消息，不重写历史。已有接受态与无密钥恢复在新模板加载前返回；本地stub与真实编译测试覆盖磁盘模板改变/删除后原system和user各出现一次及转录原字节不变。尺寸Hint仍使用原测量事实；四mode测试验证about39%页宽信息完整保留，前次Asy测试因只传explicit_mm遗漏page_w的历史记录不篡改。

独立viewer新增scripts/viewer_math.js与本地KaTeX0.18.2。先识别并保护公式，再做Markdown，最后使用受控KaTeX渲染，支持$...$/$$...$$/\\(...\\)/\\[...\\]；代码区、转义货币符号、链接目标与不配对结束符保持源码，坏公式保留完整原文。trust=false、throwOnError=true并捕获，受限展开/大小及256条缓存；折叠内容仍展开后渲染，宽公式仅容器内滚动。资源包含JS/CSS/60字体/MIT许可与逐文件SHA，官方npm归档SHAa71df261a7080b53a4be44ea1b40e8e73e84cdd5d3311239310568e76437c018。选择已修复固定版0.18.2，无CDN或运行下载；版本和校验见docs/katex-upstream.json，使用说明docs/viewer-math.md。分发包含完整模板、math脚本、字体和来源，不附平台程序/测试/缓存；旧LuaDraw245资源不动。

验证：Node真实KaTeX测试覆盖四分隔符、多行、Markdown与下标互不干扰、动态代码围栏、转义/货币/未配对、非法TeX与HTML/link安全、缺库回退和缓存上限；原viewerfresh-file/分页/切换/图片测试在C/en_US/zh_CN三locale均通过。Chromium实际file://打开checkout和解压源码包，阻断所有HTTP(S)：图6.9真实70事件显示106个KaTeX节点，独立4公式样例含2独立公式，代码原样、未配对符号保留、本地字体载入成功，网络0/未捕获异常0；390px文档宽390无横向溢出。桌面/手机与样例截图已实际查看，证据runs/viewer-math-validation和runs/viewer-math-package-validation；样例单独添加于测试DOM，不改真实JSONL。该测试直接渲染真实记录，未伪称注入了系统文件选择器或检查了该轮图片加载。

原样执行CI源码包步骤：726文件全部manifest SHA校验、独立解压Go构建、LuaDraw/Asy检索、所有prompt字节一致、两unused模板确实不存在、新模板/KaTeX资源与文档链接可搬移、导出包公式模块实跑均通过。验收ZIP在build/prompt-math-validation/export，SHA1db51e4dc199ee08c754622caa82bb35d64f9ea002d339b4ae75c2e3e3870ab3，不覆盖前轮dist/source-v0.3.0已交付包。专项runner真实编译+stub回归125.850s及最后prompt/旧system续跑42.393s均通过、runner vet通过，无付费模型调用。最终全仓go test ./...、go vet ./...与当前程序构建全部通过（runner243.777s、app79.867s、render80.307s、drawing54.107s，其余包成功或缓存命中）；当前仅本地修改，不推送或打标签，不改原会话/书稿。

## 图6.9：Asymptote本地真实模型验证

用户指定旧图6.9改用Asy测试，使用原gpt-6.1-sol与同一参考/上下文/物理尺寸100.48×119.58mm及17%重叠、10%尺寸、8submit门槛，输出runs/asymptote-figure-6.9，旧LuaDraw和书稿不变。自动模型33轮、41次工具调用、3轮比较，一次实际submit；最终重叠30.952623%、尺寸偏差0.297153%，正常通过且uncertain=false、accepted_as_is=false、warnings为空。旧LuaDraw对应25.010796%/1.172448%，本次本例像素重叠提高5.941827百分点；不是跨图/多次采样的库优劣结论。最终预览已人工查看，球面、圆锥、D2剖面、前后虚实线与坐标/角度标记具备；PDF的pdfimages检查没有位图记录，未嵌入参考扫描。

首次真实模型流程在已接受后交付中失败：Asy源码settings.tex="xelatex"和xeCJK前导被导出到外层，而外层auto固定优先LuaLaTeX，触发xeCJK必须XeTeX错误。保留原始run.stdout错误和session，不人工改模型源码；按同一接受态--resume --engine xelatex恢复成功，result.json的api_contacted=false仅代表恢复阶段，首次模型确已真实运行。只复制submitted.tex到独立目录后XeLaTeX→Asy→XeLaTeX实际通过，证明不用原会话生成的Asy/PDF缓存。

本地go/render补齐auto模式对Asy独立语句行显式settings.tex选择的尊重，保留显式--engine优先级，避免同一前导使用两个不兼容引擎。新增TestAsymptoteAutoEnginePreservesXeCJKDelivery，真实中文Asy及单独内嵌TeX auto重编通过（3.04s）；render vet/程序构建通过，图6.9真实独立TeX再次--engine auto返回engine=xelatex、ok=true。此次修复和验收记录仅本地，未推送或重做源码包；原先fea71ed CI成功不代表本次追加修复已经远端验证。模型稿、最终PDF/Asy/TeX/预览、三轮比较、首次错误与恢复/auto证据保存在忽略的runs对应目录。

## 0.3.0：四绘图库策略与独立文档依赖

用户要求支持luadraw、mixed、latex、asymptote四策略，默认保持LuaDraw。drawing.mode/CLI与JSON drawing_mode贯穿编译、runner、工具会话、提示、恢复及接受态交付，TeX engine仍独立。mixed让模型根据图选择LuaDraw/Asymptote/常规TeX；纯latex允许TikZ/PGFPlots等已安装库，纯模式拒绝其他语言。新go/render分派编译，原LuaDraw优先LuaLaTeX及独立Lua回退保留，比较/尺寸/提交门槛与回执未改。Asy调用系统asy，.asy可直接产静态PDF，内嵌asy TeX显式执行TeX→Asy→TeX；交付保留实际源码与独立TeX/PDF，不把一次普通TeX命令声称完整Asy编译。

Asymptote官方CTAN3.16资料固定vendor/asymptote-3.16，原发行ZIP36765144字节、SHA21462c4a48664b4066201f15616b537377a8085b95021ec84a68b52919ca3a22；精选337payload含325 .asy、PDF/Texinfo与许可约3.20MB，出处、逐文件SHA和原许可保留。用户已确认不打包Asy程序/运行库，只保留文档源例，编译依赖系统安装的asy。用户sudo apt补依赖后本机PATH中的TeXLive Asy3.09可用，CTAN资料版本与宿主程序版本分别记录。旧LuaDraw245文件和四上游提示原字节保留；仅新增LuaDraw专用模板把知识工具改名document_search，非Lua策略提示在runner中生成。

文档核心移除本地旧docs/doc_files/doc_frequency约两千行，直接固定上游doc-library提交a705bca4420cd2126b6072a1c7b6450f2b9cc84c；上游module仍doc-library，因此require+remote replacement到github.com/LingNc/doc-library对应pseudo版，经GitHub/sumdb下载校验，不保留核心副本或相邻目录replace。go/documents薄适配选择资源/旧参数/文本展示及裁图像素，go/luadraw.NewDocs是兼容代理。通用document_search和CLI document-search支持结构化结果、多源/Asy/PDF/TeX/Lua/Texinfo文本；旧工具名/CLI、七操作、PDF页/区域/bbox、源码行及共享频次继续验证。功能差异矩阵docs/doc-library-compatibility.md明确缓存ID重建、结果正文预算不含位置header、目录导航不计正文频次、极窄裁图受上游整页5000px约束等；grep缺省区分大小写已补齐旧行为。未声称逐字符wire兼容或Texinfo语义解析，暂缓SyncTeX精确映射不实现。

已验证：render实际nativeTeX片段/完整文档、Asy2D与静态3D、内嵌Asy TeX及独立交付重编均通过；drawing三新策略真实write/compile/compare/submit/Deliver和二次无模型交付通过，旧LuaDraw全工具回归通过。编译中间区重用固定.render-NAME，失败不返回旧PDF；TeX和Asy配置缓存在工作目录，不改HOME。三维CLI输出与已查看预览在build/backend-validation；文档真实页14裁图/七模式/缓存暖0miss、SHA同mtime失效、频次并发/race通过。包内新资源/许可证逐字节、旧LuaDraw不变与独立导出构建已专项验证；最终全仓Go test/vet通过（app82.8s、runner204.5s、render80.3s等全部包成功）、Linux构建与Windows amd64交叉构建通过（Windows未执行）；viewer/导出参数测试、YAML与嵌入Bash语法、文档相对链接检查通过。直接执行最终CI源码包步骤，652文件逐SHA、VERSION/SKILL/manifest一致、解压独立构建与mixed Asy来源检索通过；包内无本机二进制、重复doc-library核心或相邻路径依赖。最终ZIP SHA256为0cf0025481114d4acba23a837efb3453fe3ddf983173788246dc16e4c8a4e4c2，证据build/backend-final-ci-validation-r2/export-step.log；Skill YAML头由导出器规范化，额外校验头部语义与正文一致而非要求头部字节格式不变。推送与远端CI编号/状态写入build/task-state/current-requirements.md。不使用付费模型或修改外部书稿。

## 首次远端CI：跨语言路径排序断言修复

用户反馈构建失败，实际Actions运行45370931894（提交966db5d）中Go测试/vet/源码导出、ZIP验证与独立构建均成功，失败的是Node22/24的scripts/test_viewer.mjs第49行：中文预览与英文compare路径经localeCompare排序，在GitHub英文环境与本地中文环境下顺序不同。用LANG/LC_ALL=en_US.UTF-8在本地精确复现，确认是测试错误地依赖混合语言路径位置。

修复root/batch视图发现断言为路径集合一致，不改变生产查看器排序或最新比较轮次功能，保留numeric round_0010优先于round_0002的行为断言；CI两个Node版本额外分别覆盖C.UTF-8/en_US.UTF-8/zh_CN.UTF-8，本地三环境均通过。真实远端新运行结果待推送后确认，不修改Go/比较/分发语义，不打发布标签。

## 独立安装流程与推送

用户要求用install.md集中安装流程，避免冗长安装提示词。新增根install.md，说明源码包/仓库获取、SHA校验、技能目录注册、依赖与Linux/Windows构建、无模型文档验证及可选自动runner；README缩为一句安装链接。install.md纳入Skill导出清单，所引用相对路径在包内可用，完整仓库说明使用远端链接。用户已授权推送main；首次git push连接GitHub超过60秒过慢失败，HTTPS直连检查无响应；使用现有本地代理后GitHub可达，并确认旧LingNc地址301跳转到ai-npee/compare-figure，安装/克隆链接改为实际地址。安装说明相对链接与包内字节一致、308文件完整CI导出/哈希/解压构建/资源检索及app/distribution回归通过，证据build/install-ci-validation/export-step.log。不创建Release标签。

## README入口整理与源码Skill持续发布

按用户要求首页先解释主要功能：参考图片重绘、文字描述原创LuaDraw图、Markdown插图上下文和LaTeX数学配图，随后提供可复制给Agent的安装话术、自然语言使用示例和两种模式；构建/配置/开发放后面，不标注面向谁阅读。原有完整CLI、尺寸、会话、JSON、导出与验证说明迁入docs/usage.md并调整相对链接，详细接口继续链接既有文档，避免首页重复堆砌历史数据。Markdown/LaTeX指绘图上下文和嵌入目标，不夸大为整篇自动转换。

源码导出接入GitHub Actions：普通更新/PR测试和校验，版本标签与VERSION一致才可发布ZIP/SHA；CI构建的本机导出工具不进分发包，维持source-only，真实配置/缓存/转录/私有数据不入包。仅在本地准备工作流及发布说明，未经明确指令不推送、不创建远端标签或Release；本地验证与远端执行结果分开记录。本地验证通过：README/详细文档相对链接与首页信息顺序、两个workflow的YAML解析、所有嵌入Bash与Node语法、Go全模块test/vet、viewer和导出参数测试；实际307文件源码ZIP校验和、解压manifest逐文件哈希、版本一致性、排除规则、独立构建及LuaDraw资源list验证通过。此外主线直接从最终YAML读取并执行完整“Export and validate source Skill”步骤，307文件解压校验、VERSION/SKILL/manifest一致、包内构建和资源检索全部通过，持久日志build/ci-validation/export-step.log。远端Actions/Ubuntu安装步骤尚未执行，没有推送、tag或Release。该次仅说明与CI配置，运行功能版本保持0.2.2，PDF源码精确映射继续暂缓。

## 后续计划：PDF页面／区域到TeX源码映射（历史暂缓）

2026-11-29补充：用户已进一步要求实际实现“同一内容只显示一条，源码与PDF页码对应”。当前实施通用 `publications` 配对和明确标记 `text_match` 的内容关联，以下精确 SyncTeX 方案仍保留为另一种定位精度，不将文本关联冒称同次编译映射。

用户已确认先加入计划，目前没有必要实现。当前继续使用PDF文字/图片查看、grep定位和源码按行read，不新增运行依赖、不重编官方手册、不改固定vendor或现有工具接口。

未来确有需求时评估：构建阶段开启SyncTeX，生成与同次PDF严格匹配的映射；保留上游PDF原样，先以单独映射版手册验证分页。导出知识库相对路径，绑定PDF/源码SHA与映射算法版本；索引按页或bbox返回多个源码文件/行范围，复用现有read和指纹缓存。普通正文定位与LuaDraw环境/生成TikZ定位应区分粒度，不承诺图形元素能精确反查原Lua语句。文本对齐仅作为带置信度的候选定位，不能替代精确映射。目标机消费预生成映射，无需为了文档查询重新编译手册。该项当前未实现，也不是当前版本的交付门禁。

## 查看器目录实时读取与性能审查（当前，0.2.2）

用户要求检查独立viewer是否按目录实时读取、性能与页面不完善之处。它通过浏览器showDirectoryPicker的read权限取得目录句柄，扫描路径而不上传/复制目录正文；旧lazyFile缓存了File快照，同会话重新选择会停留在旧转录。另复现预读全部历史比较图、比较轮次取最早、object URL不回收、全部消息及折叠正文一次渲染，以及适屏缩放object-fit:none造成图片只显示中间一块、窄屏目录列表过长。

Chromium基线用真实8.8转录和受控内存目录句柄：加入20轮比较记录时读取44个文件；100个会话中选一份约2.99MB/4000条消息的首载约1.24s、168702个DOM节点，其他会话正文读取0；追加模拟消息后重新选择未重读文件。这是CPU/DOM和读取次数测量，不是磁盘吞吐、不声称实测系统目录对话框。证据runs/viewer-audit。修复完成并验收：fresh读取当前会话/元数据/所选比较图，最新数值轮次优先；Map路径定位、扫描与会话/图片异步取消，空目录清理旧统计；懒加载视口缩略图和比较当前图、URL按会话回收，切换/分页显式disconnect旧IntersectionObserver并清理旧思考正文映射；工具和思考正文展开后排版，时间线最新100条并可载入更早；修正preview选项、原图完整fit（支持低于10%缩放）、预览/比较图例与窄屏目录/选择器。JSONL末尾尚未完成且无换行的坏JSON暂缓，完整坏行仍显示解析错误。

最终相同Chromium受控测试：20轮比较首载44→5文件读取；4000消息首屏4002→100事件、168702→1485 DOM节点，包含固定100ms稳定等待的测量1.24s→0.16s，仅作同机CPU/DOM对比；其他会话正文读取0。重新选择读到追加消息，预览选项可用，比较只读round20不读round1，工具从10字符占位展开为1130字符正文，分页200条、快切竞态、取消旧目录扫描和空目录清理均通过，5个object URL最终全部回收，390px视口无横向溢出，浏览器异常0。真实8.8目录数据验证首屏5文件，滚动后10/10张引用图正常、41工具完整。Node parser/fresh/partial/timeline测试通过，最新报告runs/viewer-audit/after-report.json、真实会话runs/viewer-validation/browser-result.json。

实现仍是手动刷新/按需重读而非系统文件监听，未加入定时轮询；扫描O(目录条目)，所选JSONL完整读取/解析O(转录大小)，分页限制初始DOM而非输入字节。不断点载入100MB以上会话、巨大目录或缓慢网络盘的吞吐/峰值内存未作承诺；图片随所查看页逐步增加，切换/刷新时释放。

## 独立文档索引接口与原创LuaDraw绘制（前阶段，0.2.1）

用户要求让只想创作LuaDraw图的Agent/其他Skill使用既有知识库，而无需参考图。新增独立luadraw-doc入口，支持CLI字段和互斥的--request/--stdin/--jsonl；JSON接受裸工具参数或docs envelope，显式JSON覆盖CLI默认值，输入缺省operation为docs，拒绝切换run/compile。JSONL共用service与Docs实例，坏行独立报错后继续，保留request id，有失败最终exit1；单次失败exit2。原docs/luadraw-doc-search/tools调用不变。

索引/频次缓存保持原机制，CLI --cache-dir、JSON cache_dir、环境变量可设；外部程序不需模型key、reference或Markdown。文档初始化当前需要Poppler，绘图编译才需要Lua/TeX。原创图Skill流程为先frequent/精读，再编写LuaDraw、compile/看PDF、交付源码/PDF，没有参考图不报告compare分数或进入submit接受态。公开Go NewDocs/Definition/Execute/FrequentSnippet接口在独立说明中提供调用方式。

新docs/luadraw-doc.md与examples/luadraw-doc.json.example纳入源码导出，版本0.2.1；代码专项测试与Go全模块test/vet已通过。真实外部目录调用、源码包解压构建和缓存复用检验均通过：无reference/key时CLI/PDF读页、裸JSON、文件envelope、JSONL坏行和非法operation后继续有效请求，指定cache落盘且warm index mtime不变。0.2.1源码包307文件全部哈希校验、实际私有密钥/端点字符串扫描无泄漏，解压独立构建后search/frequent JSONL成功；ZIP SHA256 dd36256ca6fcd3f2dbd287bbfa64193bfea6797cdbdf59f6dc855a950bed5666，证据runs/standalone-doc-validation及build/standalone-doc-package。未调用付费模型，未修改固定vendor、比较回执或会话接受语义。

## 源码Skill、真实四图测试与知识库工具升级（前阶段，0.2.0）

本轮全部需求和验收状态持续保存在忽略的build/task-state/current-requirements.md，防止压缩上下文后遗漏；后续Agent先核对此文件，不重复发起已完成的付费绘图调用。

- 用户覆盖此前单Linux包要求：Skill现在只附生产Go源码和固定资源，不附任何平台二进制；目标机Agent按根Skill说明下载Go1.25+并首次本机构建。官方来源https://go.dev/dl/ 与https://go.dev/doc/install 。source-only exporter manifest schema2，版本0.2.0；搬移后编译/运行/再次导出已局部验证，最终清单待本轮所有改动稳定后核验。
- 用户修改的runner参数已原样迁为examples/runner.yaml.example，含中文注释；真实runner.local.yaml仅本地忽略，来源为用户授权的外部PDF2MD接入，使用gpt-6.1-sol，密钥不显示、不提交。旧JSON原样归档runs/config-migration，正式示例不再使用正常运行文件名。
- 四图全自动已真实完成：图6.9/8.8/8.9/8.10重叠分别25.010796%、62.325647%、50.890610%、35.193841%；尺寸偏差1.172448%、0.831351%、1.515310%、0.580678%；均LuaLaTeX、1次真实submit、非best-effort、无warnings。6.9及8.10保留uncertain=true；后者原扫描中部开关疑似K1，模型按原样保留并在源码注释，而非擅自改为K2。四图最终预览均已实际检查，证据runs/automatic-four-figures。此次结果代表真实模型运行；此前“未调用真实模型”均为旧阶段记录。
- 运行发现[url](images/...)普通图片链接在初始选图及image_context中各有一处旧限制，现两处均修复，并用用户精确up6/down6参数在原文图6.9第10520行验证前后图/上下文。回归同时覆盖原![...]语法。
- 根viewer.html复用DocVision专用figure_compare/viewer/viewer.html，不使用旧Python metrics viewer；只读文件夹扫描、按需加载选中会话/关联媒体，适配Go JSONL/run/result，删除截断写入功能、避免checkpoint重复；来源与MIT许可记录docs/viewer-upstream.json。已做Node逻辑与真实Chromium加载实际会话验证，浏览器选择目录句柄由测试注入，未声称自动化操作真实系统目录对话框。
- 文档工具升级包含默认search无图、模型按需PDF页/区域view、库内文件定位/直接read和高频段落缓存；自动摘要只读、不加频次，模型主动工具阅读才计数。PDF read/query/page兼容、段落合并去重/可调长度、跨平台缓存锁和完整回归仍按需求清单逐项核验，不用旧阶段结果代替新功能验收。

### 本轮交付与验证补充

四图均已从原JSONL接受快照无模型恢复，再交付为内嵌LuaDraw的submitted.tex，PDF实际由该TeX重编；best_overlap/scale_dev/uncertain原样保持，api_contacted=false表示此次重交付未触达模型，历史首次绘制确实使用gpt-6.1-sol。另把图6.9的TeX单独复制到空输入目录，CLI强制LuaLaTeX与XeLaTeX两路线均成功，后者backend明确standalone-lua+generated-TikZ。证据runs/tex-only-validation。

Go全模块test/vet及Linux/Windows编译已通过，Windows未执行。Python开发测试最初有1个模块因入口缺少dev/python/algorithms未导入，其余75项通过；补正确PYTHONPATH后该模块4项通过，合计79项；修改后的文档镜像5项再通过。真实文档payload read/query/PDF/page14、库内导航、不同snippet长度、frequent短ID选择与无图默认已在CLI验证，证据runs/final-doc-validation。目录查看器用真实会话加载和截图，测试注入只读folder handle，未操作系统原生目录对话框。频次共享对象并发精确计数与race检查通过。

### 最终源码包核验

源码包0.2.0的manifest共304个文件，分发标记source-only，Go1.25+；无二进制、真实配置或缓存，实际密钥/私有端点字节扫描无泄漏，固定LuaDraw245文件哈希一致。解压到独立目录后真实go build并使用该包程序read/query读取官方PDF第14页成功，资源不依赖checkout路径。源码ZIP位于dist/source-v0.2.0，四图TeX/PDF/会话包位于runs/automatic-four-figures；全部产物忽略，不入Git。

PDF文本索引升v4，算法版本进入指纹：分段用上一视觉行高度而非累计段bbox高度，限制每段12行/2048字符并识别保守标题边界，修复误把整页合为一段；实际page14可分段精读，旧频次坐标失效。显式list/find/grep的已返回导航文本与view的相交页面段落也计频；自动prompt摘要保持只读。

### 后续DocVision设计批注（当前不实现）

用户提出未来将全局高频与每本书高频分层：一本书内共享文档段落频次，每书最常用前10段向历史全局索引贡献；新书尚无书内记录时，使用全局高频冷启动。模型主动阅读推动频次变化，使最终知识段落有机会超过最初的目录/导航段落。自动嵌入user上下文的摘要不加次数，模型主动查看高频某条/范围及进一步读原文才贡献计数。当前独立工具只维护全局高频，不引入书籍工程、MinerU或DocVision依赖。

## 默认单Linux amd64发布（前阶段，0.1.2）

用户要求默认包只放常用Linux amd64程序，其他平台已有源码，需要时再构建。scripts/export_skill.sh和Go build命令默认目标均改为linux/amd64；保留显式--platforms及独立输出目录，跨平台构建按需触发。根VERSION/Skill metadata更新0.1.2，避免与原五平台0.1.1目录混用；旧版本产物保持历史归档。

实际默认脚本导出仅bin/linux-amd64/compare-figure一份程序，manifest仅linux-amd64、258文件；仍复用每次构建隔离目录，现存五平台缓存不会混入新包。已实际检查Go build省略platforms只生成Linux amd64；显式windows/amd64仍成功交叉编译（未执行Windows程序）。导出移动/幂等回归及app vet通过，ZIP清单/全部文件SHA/版本一致性核验，证据runs/single-platform-validation。

## LuaLaTeX缓存修复与用户复杂LuaDraw测试（前阶段，0.1.1）

用户指出当前LuaLaTeX可用，并提供准确的复杂2D/3D压力测试附件。本轮以附件为准，不再使用skills分支内嵌简单片段；两份测试原字节保存在testdata/luadraw，manifest记录完整SHA、附件名和覆盖范围，不依赖机器附件目录。

- 2D源2225bytes，SHA93706afa92a6ccbcce4fc4f67268ed49e50a472dfc68366404c2d65cdf7e4dab；3D源2124bytes，SHAaf411326f1ed64fab6a6d3ab113199ada4a45d66aeb54873b692a1e13db58547。包括patterns、plotmarks、decorations.markings、透明多边形及36×36曲面、cutfacet分层、调色板面片光照、Stealth螺旋线和数学标签。3D生成3502行TikZ。
- 已用同一LuaLaTeX命令/同一LuaDraw探针做对照：默认缓存和原分离TEXMFVAR/TEXMFCACHE/XDG目录组合失败；把三个变量指向同一可写根后成功。正式Go及Python对照统一此策略，探针和实际编译一致，缓存仅在自有临时/工作目录，不改HOME/系统缓存。此前“宿主LuaLaTeX不可用”是探针配置导致的旧结论，当前已真实验证可用且优先直编。
- 用户复杂3D回退首次暴露Unknown arrow tip kind Stealth，已在回退探针/包装中预加载LuaDraw.sty相同的patterns,patterns.meta,plotmarks,arrows.meta,bending,decorations.markings,backgrounds；不修改245个固定vendor文件。Go覆盖测试对每份附件先验SHA，再分别直编/回退，检查实际TikZ、PDF与覆盖标记；mShaded生成逐面RGB填色，不误断言必须含字面shading。
- 验证：Go各模块回归及vet通过；Python完整79项全部通过、0跳过，补齐库后运行runtime9项再次通过。新增Go直编真实测试通过；原79项中的LuaLaTeX跳过已消除。Go首次全测受源VERSION/SKILL测试中途更新影响的幂等检查，以及不准确shading字面断言，固定版本并改为实际RGB面片标记后受影响app/luadraw包复跑通过，未改生产比较回执。
- 正式运行时已更新，默认版本与根Skill元数据升至0.1.1，并重建五平台Go-only包；复杂测试只随源码测试区维护，不打进运行Skill包。仅Linux amd64本机实际执行，其他平台为交叉编译；未调用真实绘图模型。旧简单片段移到runs/rejected-simple-fixtures，不作为复杂测试交付。

## 修复Python历史小图平移失败（前阶段）

用户要求解决此前保留的小图平移失败。已复现并修复，不再作为已知失败挂账。

- 根因是dev/python/compare.py的levels_for：墨迹裁剪后画布28px、目标27格，却在没有32格层级时回退为32格。整数网格边界重复，产生零面积格子，to_grid出现invalid divide，评分被污染并选中(-2,5)错误平移。小图现在直接使用不超过画布的final格数，大图原32/64/…金字塔不变；生产Go比较及回执未改。
- 原用例正确平移仍严格断言(1,8)，且增强为100%重叠和完整图逐像素相等，并把NumPy除零/无效运算设为测试错误。附带修正原用例“至少2个起点”的错误预期：两份相同裁剪墨迹的质心重合，origin/centroid本来应去重为一次。新增不同起点确实保留两次搜索，以及24/28/31/32/33/64/96画布的正面积边界回归。
- 完整conda base Python unittest共79项：78通过、1宿主LuaLaTeX直编不可用跳过，0失败；包含GoCLI数值/JSONL和Python接受态由Go恢复的5项对照。修复仅开发原型，不需要更改Go-only发布版本或重打二进制。下方77项/1失败是修复前的历史结果。

## 仓库整理与版本化Skill发布（前阶段）

用户要求整理根目录、仓库可直接作为标准Skill、带版本号导出脚本并分批提交。正式Go实现/资源保持原位置，所有Python原型与研发算法/测试/历史查看器集中dev/python，示例配置移examples/runner.json，散落缓存仅移build/archived-cache，不删除运行结果或用户文件。

- 根SKILL.md新增name/description/license/metadata.version YAML frontmatter，兼容源码checkout与带平台bin的安装包。Go导出器从该唯一文件读正文，删除原Go内嵌Skill文案；版本由--version或根VERSION（当前0.1.0）提供，SemVer严格校验，安装包VERSION/manifest.version/metadata.version统一。
- scripts/export_skill.sh可从任意cwd使用，默认构建五平台，支持--go/GO_BIN、--platforms、--out-dir、--skip-build；输出compare-figure-skill-vVERSION目录、ZIP、SHA256。每次平台构建隔离，避免旧平台泄漏；旧输出未知文件/符号链接拒绝，不删除用户目录；安全清理本次拥有临时目录，ZIP原子替换。全新检出先创建build父目录，导出包不含Python/开发数据。
- Python迁移修正module/test项目根和prompts/vendor/scripts/.deps/build定位；完整unittest77项：75通过、1历史test_asymmetric_content_origin_compensation失败（原算法translation=-2,5而旧断言期望1,8）、1真实LuaLaTeX因宿主fontloader缓存不可用跳过。不借目录整理改历史算法。新位置GoCLI/runner恢复及LuaDraw fallback集成通过。
- Go全模块test/vet、Skill版本/正文幂等及frontmatter校验通过，脚本语法与非法版本/参数测试通过。固定vendor字节不改；Git whitespace check针对原样资源有上游尾随空白，非vendor检查通过，245个锁文件哈希均需保持。
- 最终发布验收：从仓库外cwd运行脚本，默认VERSION导出v0.1.0五平台包成功；262个manifest文件+manifest共263常规ZIP文件，逐文件SHA与ZIP校验、可执行权限、三处版本一致、Skill正文单一来源全部通过，245个锁定vendor文件均已被Git跟踪。只Linux amd64实际执行，其余交叉编译。再从仅含已提交内容的干净clone跑完整Go test/vet与首次linux/amd64版本导出均通过，证明不依赖未跟踪资源或旧build目录。证据runs/repository-validation/verification.json，版本包dist/compare-figure-skill-v0.1.0.zip与.sha256。正式发布不含Python/开发测试/运行数据。
- 分主题本地提交：657d23f原生Go+固定资源；f82431f Python归档；0a54917根Skill+版本化发布；最后同步README/接口/维护文档。没有推送远端。

## 独立尺寸CSV与Markdown上下文（前阶段）

用户明确本工具独立运行、不需要MinerU/DocVision内部工程；正式Go已删除content_list/layout/bbox/index搜索和缓存，公开CLI/JSON不再提供parse-root。旧Python原型及下方早期迁移表只作历史来源，不代表当前正式运行行为。

- 新go/measurement统一root比较API与drawing工具测量：显式mm优先，再指定/邻近sizes.csv（size.csv兼容），否则aspect_only。CSV接受注释scale_px_per_pt、BOM、quoted/相对路径；宽高mm各自直接使用，scale只保留来源不再次缩放。匹配优先完整相对路径，重名拒绝歧义；文件更新立即生效；无CSV是正常单图模式不报损坏。无内部解析文件依赖。
- root比较JSON新增text/reference_measurement/candidate_measurement/normalization；文字提供Soft-ink overlap各通道、原/候选画布mm、页宽及来源、墨迹占比/物理mm、宽高倍率和最大偏差、墨迹长宽比、应用平移/各起点、crop/输出像素/叠图图例。所有物理值在候选像素拟合前计算；拟合为等比缩到原图宽度+补白共同画布，不拉伸两个轴。drawing compare返回同样证据，提交保留overlap和同次size deviation回执。
- runner在参考图复制前保存CSV测量和页宽，比较时携带来源，避免复制到工作区后丢尺寸；显式sizes-csv与reference-mm都可用。半自动tool初始化也保存独立测量，后续沿用。默认17%/10%门槛保持。
- ResolveMarkdown与CLI接线支持Book.md+images/Book/figure.jpg+sizes.csv，run/tool/compare用source-md/image-ref选图，JSON tools compare接受source_md/image_ref；图路径以MD目录解析，支持URL编码/标题/空格/Windows分隔。单图可自动选，多图必须明确，重复basename不猜。取目标前后20行初始上下文，完整md_content/current_img/images_dir用于image_context/邻图；用户书稿不修改。外部HTTP/data图片由调用方先下载。
- 全Go `go test ./... -count=1` 与 `go vet ./...` 通过。专项完全使用临时图片/CSV/Markdown，没有任何MinerU文件：CSV 86.63×103.71/page143.93读取、候选mm两倍时overlap近1但size gate失败、不同像素同mm、无CSV aspect_only、跨调用工具、独立中文书名目录CLI/JSON、模拟模型runner真实LuaDraw编译后仍保留CSV来源。前次一项旧测试使用不存在Markdown图链接，已改成真实链接后全通过。未调用真实绘图模型。

- 最终回执边界：用户要求compare_figure文字与原版一致，已逐字采用上游figure_compare.go的Soft-ink/figureSizeSentence/formatAlignmentRuns模板，删除自行增加的画布/来源/缩放说明；Agent工具直接返回文字+图片，JSON程序接口保留结构化测量字段。新增receipt黄金用例逐字匹配用户给的14.74%/1.7%回执。尺寸策略没有另加门槛：已实读上游tools.go253-355，compare只报告，submit原本配置MaxScaleDev时会拒绝超限；原SUBMITTED/REJECTED与8次后best-effort保持。前文描述的额外文字已被此收敛替代。
- 五平台Go程序与Go-only Skill已重建，重复导出written=0/unchanged=261。开发对照test_go_cli/test_go_runner5项全部通过；没有改变重叠算法的数值契约。实际发布程序在runs/independent-validation独立目录运行图片+CSV/Markdown、翻倍mm、单图无CSV、持久image_context，验收JSON保存在该目录。仅Linux amd64实跑，其余平台交叉编译；ZIP更新为dist/compare-figure-skill-go.zip。下方双模式/完整迁移测试为前阶段记录。

## 双模式Skill与有界默认输出（前阶段）

用户要求在完整Go程序上分自动与Agent半自动两模式，默认都17%重叠。一个Skill入口已明确模式选择、完整操作顺序、图像查看和停止标准：自动run/auto由给定model/baseURL/key驱动；半自动当前Agent亲自写LuaDraw，直接调用docs/luadraw-doc-search、compile/luadraw-compile、compare，无需另一个模型。原11工具另有tool/agent-tool持久状态CLI，支持跨调用compile→compare→submit→deliver。

- 自动模式新增临时api_key/--api-key、--api-key-file；原--api-key-env及配置继续支持。模型URL/名称/key直接接入的真实编译+模拟API测试已通过，默认run.json门槛0.17；run.json/session.jsonl/result.json均未包含临时key。
- compare增加--reference/--candidate别名、百分比--threshold/--pass-threshold、尺寸门槛、参考/候选毫米、crop/detail/zoom/worst-region/inline-images。响应增加similarity_percent与thresholds的实际值/两个gate状态，固定result.json保存完整结果。比较不达标是有效结果（exit0/passfalse），不能只看进程码当验收。
- 默认输出改为OS临时根下用户/当前工作目录/操作对应固定槽，可用COMPARE_FIGURE_OUTPUT_ROOT指定根。ProcessRequest库、compare命令、JSON tools共用；同工作目录比较下一次覆盖comparison.png/metrics.json/result.json。文档CLI将唯一渲染图发布为预览/document.png后只删除本次自有渲染，重复调用不累积图片。不扫用户目录或旧版本遗留临时目录；需要保存或并行的调用显式out_dir/--out。
- 半自动直接CLI支持文档精确检索/源码read/PDFview百分比区域、真实编译与图片回传。修正未显式设置的right/bottom/page零值误传导致默认裁剪失败；数值参数只转发用户实际给定项。
- 新增Go专项验证：共享ProcessRequest重复5次只有固定3文件；半自动CLI固定输出/17%门槛/85%覆盖/显式目录/base64；Dpolyline3d真实手册定义和默认附图连续3次路径不变、文件数不变；自动直接key不落盘。
- 最终Go全模块 `go test ./... -count=1`、`go vet ./...` 通过，包含Agent工具跨调用真实write/compile/compare/submit/deliver/re-deliver、17→0.17与后续50%覆盖、Markdown上下文、工作区原图绑定、共享锁。开发对照test_go_cli/test_go_runner共5项通过，原型数值与接受态恢复兼容。未调用真实绘图模型。
- 五目标linux-amd64/linux-arm64/windows-amd64/darwin-amd64/darwin-arm64已重建；只Linux amd64本机执行。实际Skill导出261文件，重复导出written0/unchanged261；清单含modes和默认门槛，ZIP不含Python且逐文件SHA核验。发布包内程序实际执行双模式help、无key文档/3D编译/重复比较，默认17%，比较固定3文件、文档固定1图，输出路径均稳定。验收JSON在runs/modes-validation/verification.json；已更新dist/compare-figure-skill-go.zip。之前runs/go-native-validation及下节为上一版本验收记录。


## 完整原生Go runner与Go-only Skill（前阶段）

最新要求将完整Python runner再迁移为幂等、多平台Go程序。已新增go/session、go/luadraw、go/drawing、go/runner、go/app、go/distribution，根Go包新增共享ProcessRequest；命令为run/tools/compare/environment/build/export-skill。Python只作开发原型/测试，Go程序不通过Python桥接。对应关系与用法见 [go-native.md](go-native.md)。以下Python演进与“未运行Go”等文字均为历史时点记录。

- 完整迁移11工具、真实LuaDraw环境探针/编译回退、MinerU测量、RE2 grep、上下文/邻图/软预算、PDF局部高分辨率重渲染、文档查询文字+官方PDF图、提交和已接受源重编。Rasterize支持pdftoppm/pdftocairo；原始测量在拷贝参考图前保存。
- 三协议请求体/SSE、Responses图片和加密项、Anthropic图片/思考签名、Chat多工具分片、tool_choice none、模型参数与retry/backoff按原型核对。API错误脱敏；退避2/4/8/16/30秒可取消。修复了首次Probe与缓存切片类型不同触发的panic，并覆盖fresh Compile成功/失败收账。
- 幂等语义具体覆盖：相同输入自动恢复，不同输入拒绝混用；完成后不重复模型请求、不需密钥；接受后交付中断无模型重编；初始化失败重试保留原任务/图；进程锁和死锁拥有者恢复；移动工作区的产物路径重定位；模型wire名多别名按文件顺序解析，避免map迭代随机性。
- 复核真实集成走七次模拟模型请求：初稿、issues、write、compile、compare、submit、pass，确认未被旧submitted状态提前停止；无结论时保留已接受源。压缩/检查点续跑、预算grace、Unicode日志修剪和自定义Completer计轮有Go专项回归。
- 最终Go1.25.11的 `go test ./... -count=1` 和 `go vet ./...` 通过。所有绘图模型请求使用本地模拟服务；真实Lua/TeX/Poppler用于编译、尺寸、文档、图像验收，未访问真实绘图模型API。
- Python开发对照命令为 `PYTHONPATH=.:algorithms:tests python -m unittest test_runner test_vector_tools test_vector_metrics test_go_cli test_luadraw_docs test_luadraw_runtime test_luadraw_session test_tools_cli test_go_runner -v`（conda base）。结果71项：70通过、1真实LuaLaTeX宿主原因跳过。新增test_go_runner由Python实际生成接受态、在尚无result时直接交给Go无模型恢复，然后重复收账；原型分数/透明/缩放/平移/mm fixtures仍通过。
- 使用原生build命令、CGO_ENABLED=0构建linux/amd64、linux/arm64、windows/amd64、darwin/amd64、darwin/arm64五目标；已核对ELF/PE/Mach-O和架构，Linux两目标为静态ELF。仅linux/amd64在本机执行；其他四目标只有交叉编译，不能称为目标机验收。Build记录在build/platforms/build.json。
- 实际export-skill发布包在dist/compare-figure-skill，261文件及manifest；第二次导出written=0、unchanged=261。全部SHA256与245个固定vendor原文件均核验，零.py/.pyc/.pyo。Go-only ZIP为dist/compare-figure-skill-go.zip；最终条目数、字节数与SHA256记录在runs/go-native-validation/verification.json。发布归档使用标准ZIP格式，不引入Python导出选项。
- 发布包内Linux程序实际运行environment、3D compile与docs query，均返回纯JSON和有效图片；可移动导出测试在与源码无关的目录运行成功。本地验收请求/结果、PDF/预览与verification.json在runs/go-native-validation（忽略）。该目录和dist/build均为本地可重建产物，不提交个人运行数据。
- 文档发布验收额外发现Poppler XML属性大小写（xMin/yMin/xMax/yMax）误读，导致零坐标/整页合块，已改正并提升索引schema强制旧缓存失效，增加精确方法名优先和真实坐标断言；避免把通用3D提及当作方法用法。未接受任务续跑现恢复submit_attempts，保留8次门槛；对应真实runner回归通过。
- 本机LuaLaTeX的fontloader缓存不可写，程序如实标记lualatex_usable=false；已实测texlua→生成TikZ→XeLaTeX/pdfLaTeX。未验证本机不可用的直接LuaLaTeX成功分支，不宣称真实模型重绘质量或所有输入跨实现逐位一致。旧compare.py小图平移失败仍按历史记录保留，未改变旧算法。

## 原始算法提取

最初从 [DocVision](https://github.com/LingNc/DocVision) 的 `3761927db079db7e10aa9fbf560fe9ddc8960bb4` 提取，保留 MIT 版权。

- [compare.py](../dev/python/compare.py) 来自 `figure_compare/algorithms/compare.py`，保留旧版实验CLI行为；同内容Skill副本已删。
- [viewer.html](../dev/python/viewer.html) 来自上游比较结果查看器，离线查看指标与叠图。
- [旧Go算法](../go/compare.go) 及其测试仅保留图像算法，不包含原宿主会话。
- [容错指标](../dev/python/algorithms/robust_metrics.py) 与 [校准工具](../dev/python/algorithms/calibrate_metrics.py) 保留研发用途，不混入主门槛。

## Python会话演进

第一版独立runner曾参照旧实验会话重写：精简系统提示词、完整LaTeX文档输入、50%默认门槛、额外哈希门槛、仅Chat Completions、禁止局部比较授权。它只完成了独立闭环，**不是生产矢量阶段的等价移植**。该实现已被本轮迁移替代，其8项旧测试随协议变化改为新的源契约测试。

用户明确要求完整迁移矢量图阶段后，基准更新为源仓库 `20faca6aaaf8d9469b3ee68e5ff7477437b7a0d7` 的 `RunTikZSession` 生产接线。详细来源、契约映射及独立输入适配在 [migration.md](migration.md)，文件哈希在 [upstream.json](upstream.json)。

- 绘图/复核的system和user四份提示词逐字复制，以哈希测试保护，不再手写精简版。
- 完整迁移10个工具、正文片段包装和导言区提升、PDF局部高分辨率查看、原图/邻图查看、扩展上下文、view软预算、生产版比较与提交门槛。
- 默认门槛恢复生产版0.17重叠/0.10尺寸偏差/8次提交后退让；隐藏参数、动态阈值、uncertain与merges保持源语义。`compile.merges`数组累积、`submit.merges`定义字符串却未使用的不对称也保留。
- [vector_metrics.py](../dev/python/vector_metrics.py) 迁移当前生产Go算法，加入mm尺寸与aspect退化。Catmull-Rom按锁定的x/image v0.39.0实现，而非换成Lanczos；Go负整数除法、行优先积分、原始精度分数等也按源码处理。未运行Go，不宣称跨语言逐位一致。
- [vector_measure.py](../dev/python/vector_measure.py) 迁移MinerU尺寸祖先查找/根目录索引和尺寸提示；入口复制原图前保存测量，独立素材支持显式印刷尺寸。
- [vector_session.py](../dev/python/vector_session.py) 替代宿主会话服务，支持Chat/Responses/Anthropic、SSE组装/非流降级、完整工具回执后再回图、预算/压缩、媒体文件转录与续跑。
- 接受提交后持久保存现场；交付前中断不重新请求作图模型。压缩后的统计仅来自保留历史；续跑不注入开场文字或重复原图。已交付收账须仍满足当前阈值。
- 可选视觉复核将问题打回同一会话，按源策略在复核不可用/缺少结论/达到轮次上限时警告并交付当前版本。
- 为保持grep的RE2语义，添加Python google-re2依赖。工作区共享conda目录只读，本机依赖安装到被忽略的 `.deps/`，解释器仍为conda base；没有改共享环境。

旧 [compare.py](../dev/python/compare.py) 的CLI与数值行为保持不变，新生产会话走 [vector_metrics.py](../dev/python/vector_metrics.py)。这两条路径对应不同的上游版本与门槛策略；合并前必须明确兼容性，不能用旧评分器冒充当前生产行为，也不能静默改动历史CLI结果。

## 指标边界

传统主分是RGB软墨重叠均值，不等于语义正确。生产版另在归一化前量mm尺寸，未知物理尺寸时只比墨迹宽高比。候选缩放后看上去吻合，不代表印刷尺度正确。

附加指标包括严格灰度Jaccard、默认2像素半径容错覆盖和默认64格粗结构重叠。综合视觉分默认0.65×容错覆盖+0.35×粗结构重叠，未接入生产submit。

旧CLI的adaptive-v1门槛为 `clamp(base + 10*(0.5-confidence) - 12*(difficulty-0.5), min, max)`，仍是未校准启发式，与生产固定门槛无关。

## 已知问题与验证范围

旧CLI最初在本仓库与源仓库均复现：

- `test_asymmetric_content_origin_compensation` 期望平移(1,8)，实际(-2,5)，伴随小图网格除零/无效值警告。旧算法保持原实现，未借会话迁移更改它。
- 校准工具仍把 `content_ink` 返回的tuple传给 `progressive_overlap`，接口待更新。

新迁移测试覆盖提示词哈希、工具定义/操作、上下文、尺寸、软预算、隐藏退让和动态阈值、源算法边界、转录/压缩/续跑收账、三种本地模拟API及真实XeLaTeX/Poppler交付。没有读取私人配置/密钥，没有请求真实模型API，也没有运行Go。

## LuaDraw 与 Go JSON 工具升级

后续用户要求升级Go生产算法、强制LuaDraw、提供快速文档检索附图与宿主编译回退。该变更是原生产迁移之后的新策略，原四份提示词作为哈希基线仍不改；当前默认使用新增LuaDraw提示词与11工具的LuaDrawHarness。

- LuaDraw固定3.7，邻仓0.3.6实际是exam-zh；完整245个分发文件与官方PDF原字节复制，独立lock记录SHA256。无隔壁仓库运行依赖。
- 参考DocVision本地origin/feat/skills `f0c00e975588bbea10f1f3873f2cb53f9d1829c0` 的SK-I16预编译、测试与官方索引。没有切分支、改源仓库或联网拉取。参考脚本与MIT许可保留在vendor/docvision-skills。
- LuaDrawRuntime检测工具版本/宏包/模块并实际编译。优先真正可用的LuaLaTeX，否则同一LuaDraw源通过Lua/texlua生成TikZ再走XeLaTeX/pdfLaTeX。主稿可用figure.lua或单个LuaDraw环境TeX正文；拒绝纯手写TikZ，编译失败返回真实日志，不把命令存在误报成可用。
- 本机LuaLaTeX存在但luaotfload/fontloader报告缓存不可写，检测标记不可用；真实texlua→TikZ→XeLaTeX的2D/3D/中文数学标签通过。相关direct测试按原因跳过，未报成通过。
- luadraw_doc在同一调用里返回官方教程/源码/例子文字、页码位置与PDF局部图片；支持手动指定PDF区域和源码行窗口。优先PyMuPDF，可退到Poppler bbox；索引按stat fingerprint失效、跨会话共享暖缓存。MuPDF注释警告不污染JSON stdout。
- Go升级到同一20faca6生产算法；已额外核对较新origin/feat/skills的figure_compare.go，两分支Git blob均为749d735ad5166d3690aec09c83b665103435cfd5，算法源码无分支差异。独立module锁x/image0.39.0。Go1.25.11上test/vet/build成功；CLI支持单请求/JSONL、PDF/image输入、系统临时输出、路径/base64图片、全图评分后裁图、负值关闭门槛和每次PDF临时目录清理。
- tools_cli统一compare/docs/environment JSON接口；compare_backend复用一个Go子进程，未构建binary时auto用生产Python，强制Go时缺binary即报错。
- 已接受稿与后续未提交草稿分别保留；交付重新编译已接受LuaDraw编辑源并保留其同次评分。version3新目录支持接受后交付中断恢复；旧version2的TikZ会话不直接混用。
- 本机合成640×480图（5次暖运行）Go JSONL比对中位约319ms，官方文档纯文字暖查询约37ms，仅为本机fixture测量。实际证据放忽略的runs/luadraw-validation。

完整JSON契约和运行命令见 [tools.md](tools.md)。最终生产/新增验收命令：

```bash
conda run -n base env PYTHONPATH=.:algorithms:tests python -m unittest test_runner test_vector_tools test_vector_metrics test_go_cli test_luadraw_docs test_luadraw_runtime test_luadraw_session test_tools_cli -v
```

结果70项：69通过、1按真实LuaLaTeX fontloader缓存限制跳过，退出0。包含texlua→XeLaTeX与texlua→pdfLaTeX实编、Xe失败后继续PDF的选择测试、真正多轮视觉修正、单JSON编译返回PDF/inline图片，以及可重放3D编译请求。Go test/vet/build通过，固定245文件哈希核验和git diff --check通过。

仓库完整发现回归此前已复现旧compare.py小图平移失败（期望1,8，实际-2,5）；该旧实现和测试未修改，不能把相关验收全绿称作旧CLI问题已修复。没有调用真实模型API；实际模型绘图质量尚未验收。

## 维护

生产会话各模块只维护一份，避免为Skill重复复制。旧CLI是明确的兼容入口，不是新会话评分器。真实素材与运行结果放被忽略的 `runs/`，本地二进制依赖放 `.deps/`，预览集中归档。重要变更同步README、AGENTS与迁移说明；上游更新时先更新来源版本/哈希，再核对工具与测试。
