<div align="center">

<img src="resources/icon.png" width="128" alt="Spotify Cloudy 图标">

# Spotify Cloudy

**基于 Cloudy 的本地定制版 —— 原生、轻量的第三方网易云音乐桌面客户端**

[![许可证](https://img.shields.io/badge/license-AGPL--3.0-555)](LICENSE)
[![基于](https://img.shields.io/badge/based%20on-nya--owo%2Fcloudy%20v1.5.2-555)](https://github.com/nya-owo/cloudy)
![版本](https://img.shields.io/badge/version-1.5.2-e0606a)

</div>

> 这是一个**非官方**的个人修改版（fork），不是 [nya-owo/cloudy](https://github.com/nya-owo/cloudy) 的官方发布。
> 与网易云音乐、Spotify 均无关联；音乐版权归各权利人所有。
> 本仓库按 [AGPL-3.0](LICENSE) 公开修改后的源码，原项目及全部上游成果归原作者与贡献者所有。

## 这是什么

在 [Cloudy](https://github.com/nya-owo/cloudy) **v1.5.2** 的源码上，按自己的使用习惯做的定制：
改了名字和图标，接入了 QQ 音乐，给网易云不供流的会员歌加了一条兜底，歌词翻译也按自己的偏好改了字号。
除了下面列出的改动，其余功能与原版一致（原版的 `CHANGELOG.md` 也一并保留）。

## 和原版的区别

### 品牌：Spotify Cloudy

- 应用显示名改成 **Spotify Cloudy**：窗口标题、托盘、设置 / 关于、提示文案、下载目录名等
- 图标换成 Spotify 标志：应用图标、托盘 / 任务栏、空页面、启动画面
- 启动动画：正中的 Spotify 标 + 绿色光晕 → 旋转 → 飞入播放栏封面，名字在下方居中
- `mygo.json` 的 `name` 仍是 `Cloudy`，`windows.displayName` 设为 `Spotify Cloudy`

### QQ 音乐

- **搜索合并**：搜歌时列表 = 网易云 10 首 + QQ 音乐 5 首；标题显示「搜索 · 找到 N 首（网易云 10 + QQ 音乐 5）」，结果缓存 10 分钟
- **QQ 音乐歌手页 / 专辑页**：歌手照片与简介、热门 50 首、专辑列表与曲目
- **周杰伦歌手页**：网易云没有周杰伦版权，他的歌手页改用 QQ 音乐的热门曲目替换（`qqCatalogSingers`）
- **QQ 音频解析**：点 QQ 曲目时按 songmid 走 QQ 官方 web 接口取 vkey 与歌词（`internal/qq`）；取不到时提示「这首歌暂时没有可用音源」

### 会员歌兜底（meting）

网易云返回「不可播放」（VIP / 无版权）时，播放器不再直接放弃，而是依次尝试：

1. meting 接口：GD Studio（`music-api.gdstudio.xyz`）→ 祈杰 API（`api.qijieya.cn`），按网易云歌曲 ID 取流
2. QQ 音乐按歌名 + 歌手搜索（`qq.Find`）

同时放开了「灰色歌曲」的拦截：点在列表里显示为不可播的歌（`playGrey`）时直接交给播放器去试；
列表的「播放 / 随机播放」「继续听」「历史日推」等入口也不再过滤掉这类歌（`tryable`）。

### 歌词

- 非中文歌词：自动按歌名 + 歌手去网易云匹配**译文**，和原文一起显示；匹配不到就用 QQ 歌词自带的
- **翻译字号 = 原文的 80%**：正在播放、律动、迷你窗 / 分析页、桌面歌词一处不落

### 界面

- 首页只保留「今日为你推荐」「私人雷达」两个模块（去掉「官方榜单」「推荐歌单」）
- 关闭应用内更新检查：避免被上游官方版覆盖（`lastVersion` 等标记照常写入）

## 已知限制

- **QQ 音乐付费歌（包括周杰伦）**：不登录 QQ 音乐账号时，官方接口拿不到播放地址，点开只会提示「这首歌暂时没有可用音源」。
  这是账号级限制，不是这里的 bug；要听全曲，只能自己在 QQ 音乐有权益，或者用本地音乐文件。
- **meting 是第三方公益接口**：可能限流、失效，或者没有某首歌；两个源都失败时，播放器会显示「这首歌需要 VIP 才能播放」。
- 只在本机 Windows x64 上构建、验证过（150% 缩放屏）；macOS / Linux 没有测试。
- 版本号沿用上游的 `1.5.2`；`CHANGELOG.md` 是上游的更新日志，不记录本仓库的改动（看 commit 历史）。

## 构建

需要 Go 1.27.3+（`go.mod` 里用 `tool` 引了 `github.com/egoist/mygo/cmd/mygo`）。

```bash
git clone https://github.com/JiangYuehang/cloudy-plus.git
cd cloudy-plus
go mod download
go tool mygo build     # 产物在 build/windows-amd64/
```

Windows 产物：`build/windows-amd64/Cloudy.exe` 和 `cloudy-setup-1.5.2-amd64.exe`（安装包）。
`build/` 不入库（见 `.gitignore`）；本仓库也没有发布预编译包。

测试：

```bash
go test ./internal/player ./internal/netease ./internal/download ./internal/lyrics
```

## 目录

- `internal/app` — 界面与交互（MyGo 即时绘制，无 WebView）
- `internal/qq` — QQ 音乐接口（**新增**）
- `internal/meting` — 会员歌兜底（**新增**）
- `internal/player` — 播放器（**改**：`ExtStream` / `ExtLyrics` / `Fallback` 钩子，`openCached` / `openRemote`）
- `internal/app/qq_artist.go`、`ui_qq.go`、`ui_qq_artist.go`、`extsource.go`、`fallback.go`（**新增**）
- 其余与上游相同：`internal/netease`、`internal/lyrics`、`internal/download`、`internal/local`、`website/`、`docs/` …

## 上游与致谢

- [nya-owo/cloudy](https://github.com/nya-owo/cloudy) —— **本仓库基于它的 v1.5.2**，感谢原作者
- [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic)、[egoist/mygo](https://github.com/egoist/mygo)
- Lucide（图标）、NeteaseCloudMusicApi（eapi 参考）、folia-major（歌词动画参考）、
  sherpa-onnx / Qwen3-ASR / Silero VAD（本机语音识别）、LXGW WenKai（字体）等，详见上游 README 与许可证说明
- 以及上游所有的贡献者

## 许可证

[AGPL-3.0](LICENSE)。本仓库是修改版：再分发时请保留本许可证、注明修改，并向使用者提供对应源码。
