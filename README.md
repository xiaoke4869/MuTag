# MuTag — MyGo 音乐标签与曲库

MuTag 使用 MyGo、Go、React 和 Rust lofty 管理本地音乐、匹配标签并播放歌曲。

[桌面界面与操作指南](docs/ui-redesign.md) · [曲库预览](docs/library.png) · [标签编辑](docs/tag-workspace.png) · [歌词预览](docs/lyric-workspace.png)

桌面端支持扫描曲库、匹配元数据、编辑标签和歌词、搜索下载及播放。浏览器预览使用虚构曲目和合成音，适合体验界面。Android 目录授权与前台播放服务尚未接入。

## 已实现

- MyGo 应用入口、窗口与类型化 IPC（`mygo.Bind` + 自动生成 TS 客户端）
- SQLite 曲库（MyGo SQLite 插件），打不开时自动降级到内存存储
- 内置 7 首 4 秒 WAV 示例曲目，启动即可播放
- 桌面目录选择、扫描与取消、移除扫描位置、文件名解析、保留已有索引标签、初次读取内嵌标签
- 全页标签与歌词编辑、按歌曲保留会话草稿、按匹配度展开全部结果、单页保存与撤销、多选自动匹配
- 读取实际曲长并回填旧索引，按歌手、标题、曲长和发行版区分同名候选，缓存发行版详情
- MusicBrainz 与可选网易云标签搜索、独立封面选择、LRCLIB 与网易云歌词多版本预览
- 内嵌和同名 LRC 独立写入、本地歌词导入、批量补词、同名歌词及内嵌封面随标签撤销
- 按 `{标题}-{艺术家}` 等模板预览和重命名，保留扩展名并同步移动同名歌词与封面
- Rust `lofty` 原生标签模块（桌面）：标题、艺术家、专辑艺术家、专辑、流派、年份、音轨/碟号、
  注释、歌词、内嵌封面写入，支持另存 `.lrc`，保留未知标签帧
- MyGo `ffi` 适配器：启动时自动加载 Rust 库，缺失或 ABI 不匹配时降级到只更新索引
- 标签逻辑快照与撤销（当前为内存级，应用前自动快照）
- 下载管理支持搜索歌曲、自动选取最高可用音质、按歌名和歌手命名，也可使用音频直链。支持暂停、继续、取消、重试和查看进度。
- 播放器：队列、上一首/下一首、暂停/继续、进度、音量、系统媒体键（桌面）
- 设置页：写入策略、ID3 版本、封面尺寸、并发数、Provider 开关
- 响应式 UI：桌面分栏，设置在主窗口右侧展开，分区菜单随滚动高亮并支持点击跳转，窄屏切换为底部导航和简化播放条

## 尚未接入

- 设置项与写入链路的联动：ID3 版本当前固定为 2.3，封面按原始尺寸嵌入，
  并发数目前仅保存偏好
- 持久化批量快照/撤销历史（当前快照只保存在进程内存）
- Android SAF 目录树、document fd、原地写标签
- Android 前台播放服务 + MediaSession（Go audio 目前会随应用生命周期）
- yt-dlp 网页/流媒体解析（桌面端）
- APE / DSD / WavPack 解码（v1 只覆盖 MP3/FLAC/M4A/OGG/WAV）
- 持续集成和跨平台界面自动化测试（已有 Go、前端、Rust 测试）

## 工具链

- **Go 1.27.3+**（MyGo 的 `go.mod` 要求）
- **Node.js 22+ / npm**（也可以用 Bun；本仓库脚本默认 npm）
- **Rust**（`lofty` 标签模块；`mygo dev` / `mygo build` 会自动编译）
- **Android**：Android Studio、SDK、NDK、JDK 17+
- 桌面端 WebView：macOS WKWebView、Windows WebView2、Linux WebKitGTK 6

## 运行

```bash
npm install
npm test           # 前端逻辑回归测试（Node.js 22.6+）
npm run dev:web    # 浏览器预览使用 src/lib/preview.ts 的演示数据
```

使用 go.mod 中固定版本的 MyGo 工具启动原生窗口或构建 macOS 本地应用。

```bash
go tool mygo dev
go tool mygo build -skip-dmg -sign -
```

开发包依赖 `mygo dev` 注入的前端地址。Apple Silicon 本地独立运行请打开 `build/darwin-arm64/MuTag.app`。浏览器模式不会访问文件或发起实际下载，示例曲目使用合成音。

Android：

```bash
npm run dev:android
npm run build -- -platform android
```

`mygo doctor` 会检查缺失的 SDK/NDK/Xcode 等依赖。

## 标签与歌词

MP3 会保留 USLT 中的歌词原文，并将带有效时间轴的歌词另写为 SYLT 同步歌词。要给旧文件补写同步信息，在「歌词」页选择「本地歌词」下的「内嵌歌词」，勾选「重写内嵌同步歌词」后保存。需要外置歌词的播放器可同时勾选「另存同名 LRC」。已有同名文件需要明确选择替换。

MuTag 播放时会把本地封面提供给系统「正在播放」。访达的「快速查看」会独立读取文件，部分 FLAC 即使已嵌入封面也可能没有封面缩略图。

旧曲库重新扫描即可补齐缺失的曲长。选中歌曲后按 `⌘ I`，可在全页编辑器中选择发行版、封面和歌词。点击匹配结果预览，按 `⌘ S` 直接保存当前页。默认勾选将匹配封面嵌入歌曲文件，保存时不会生成独立图片。打开「歌词」可导入 UTF-8、GB18030 编码的 LRC 或 TXT。选中「写入内嵌」时会根据设置预选「另存 LRC」，已有同名文件需单独勾选替换。纯文本或只有零时间戳的歌词只能内嵌。

「设置 → 标签来源」中的网易云音乐实验选项默认关闭。仅在有权使用相应数据时启用。它使用公开可访问的站点接口，无需提供账号，接口及曲目可用性可能变化。启用后搜索会发送歌曲标题和歌手，取详情时发送站内歌曲 ID。MusicBrainz、Cover Art Archive 和 LRCLIB 开关独立。

多选后使用「批量自动匹配」，按需开启「补全缺失的同步歌词」。支持只补歌词。批量处理跳过已有内嵌或同名歌词的曲目，遇到版本冲突、缺少曲长或时长差超过 2 秒时需手动核对。通过编辑器逐首撤销最近一次写入，退出程序后快照失效。

常规测试不依赖外网。运行 `MUTAG_TEST_SOURCES=1 go test -count=1 -run TestLiveSources -v ./internal/metadata` 可以使用固定样本联网检查三家服务。有 FFmpeg 和本地原生库时，`go test -count=1 -v ./internal/tags` 会额外生成五种临时音频验证写入和撤销。

## 下载歌曲

在桌面版「下载管理 → 搜索歌曲」输入歌名或歌手，点击「搜索」。关键词会发送至 `flac.music.hi.cn` 的默认歌曲搜索源。列表逐页加载，可暂停加载或在请求失败后重试。浏览器预览只搜索示例曲目。

点击某首歌旁的「下载」，MuTag 会在后台选择 FLAC 或可用的最高码率 MP3。完成校验后，文件名采用「歌名 - 歌手.扩展名」。没有歌手时只用歌名，重名时追加 `-2`、`-3` 等序号。

点击右上角「下载记录」查看进度、音质和保存位置，或暂停、继续、取消任务。按钮上的数字表示未完成的任务数，包含已暂停的任务。下载失败时可在记录中查看原因并点击「重试」。

在「设置 → 下载目录」中选择目录并保存。默认目录为 `~/Downloads/MuTag`。修改后对新建任务生效，暂停后继续使用该任务原来的目录。

## 目录

```
main.go                  MyGo 入口：Bind 服务、开窗口、Run
mygo.json                name / identifier / Vite 命令 / 绑定输出
internal/
  app/                   依赖装配、窗口、示例曲目、事件
  domain/                跨 IPC 的领域类型
  files/                 FileRef 抽象（PathRef / SAFRef 占位）
  storage/               Store 接口、SQLite、内存降级
  library/               曲库查询
  scan/                  目录扫描
  metadata/              多源匹配、发行版缓存、歌词搜索和详情
  tags/                  Tagger 接缝、Rust 适配器、候选/应用/撤销
  download/              歌曲搜索、音质选择、直链下载与任务
  player/                MyGo audio 播放器、媒体键
  settings/              本地设置
  system/                运行环境信息
  jobs/                  任务列表
native/tags/             Rust lofty 模块、C ABI、Go ffi 绑定、cargo 构建清单
src/
  main.tsx               React 入口
  router.tsx             TanStack Router
  mygo.ts                自动生成的类型化 IPC 客户端
  lib/                   运行环境适配、演示数据、曲库与标签逻辑
  components/            AppShell、PlayerBar
  pages/                 曲库、扫描、下载、设置
  style.css              设计系统与响应式布局
tools/genicon/           生成 resources/icon.png
```

## Rust 标签模块

桌面端已经实现，入口在 `native/tags/`：

- `rust/src/lib.rs`：`lofty` 读写标签、封面、歌词、sidecar、快照/恢复；所有入口返回 JSON
  envelope，遇到 panic 会转成错误而不是跨 FFI 展开。
- `tags.go`：`ffi.New("mygo_tags", manifest)` + `Bind`，用 `unsafe.Pointer` / `ffi.GoString`
  接收并释放 Rust 分配的字符串。
- `mygo-plugin.json`：告诉 MyGo CLI 用 `cargo build ./rust` 构建 `libmygo_tags`。
- `internal/tags/rust.go`：把 `files.Ref`、`domain.TagPatch` 转成原生请求；封面 URL 由 Go 下载
  到临时文件后交给 Rust，Rust 不直接访问网络。
- `TagsService.Apply` 在写文件前取快照，`Undo` 调用 `Restore` 并回写索引。

构建和测试：

```bash
cargo test --manifest-path native/tags/rust/Cargo.toml
mygo native build -target host ./native/tags
go test ./...
```

`mygo dev` / `mygo build` 会自动编译 Rust 库；如果库缺失或 ABI 不匹配，应用会打印警告并继续
以只更新索引的模式运行。详细协议见 `native/tags/README.md`。

写文件时只修改文件的**主标签**，默认只填空白字段，未知帧保留。快照目前是逻辑快照（已知字段 +
封面），保存在进程内存中，重启后不能撤销。

## 生成客户端说明

`go tool mygo generate` 根据 Go 服务和事件生成 `src/mygo.ts`。浏览器数据单独存放在 `src/lib/preview.ts`。服务入口 `src/lib/services.ts` 根据 MyGo 运行时是否存在选择实现。生成客户端不会覆盖演示数据。

## 隐私与使用须知

- 请仅下载和使用你有权获取的音频、封面与歌词。第三方服务返回的内容及其可用性由服务方决定。
- 在线匹配会向启用的服务发送曲名、艺术家、专辑、曲长或曲目编号等查询信息。可在「设置 → 标签来源」中关闭相应服务。下载管理中的歌曲搜索使用独立的第三方服务。
- 本地曲库会记录文件路径和下载任务。手动添加的下载直链会完整保存在下载记录中，请避免使用含账号、密码或访问令牌的链接。反馈问题时请先遮盖路径、链接和个人曲库信息。
- 标签写入必须先快照、可撤销；默认只填空字段。当前快照是内存级，持久化批量撤销仍需补上。
- 设置保存在用户数据目录的 `settings.json`，其中的 API Key 字段未加密。请勿公开该文件、曲库数据库或原始日志。
- `audio/aac` 是 LGPL 2.1+，本项目没有导入它；如果需要 AAC 解码，请用原生模块或遵守 LGPL。
- Android 的 SAF 与前台播放服务需要单独实现；不要用 `MANAGE_EXTERNAL_STORAGE` 绕过。
