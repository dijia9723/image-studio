# 运行与配置

[返回项目首页](../README.md)

## 运行方式

桌面应用由 Wails 提供窗口和原生保存对话框，构建时会把前端嵌入桌面二进制。`server/cmd/server` 是独立的 Gin HTTP API 入口。通过浏览器开发时，使用 Vite 单独运行前端。[浏览器与桌面开发步骤](../README.md#从源码运行)

| 环境 | 默认监听地址 | 本地配置 | 默认数据目录 |
| --- | --- | --- | --- |
| 开发 | `127.0.0.1:19724` | `server/config/config.dev.yaml` | `server/data-dev/` |
| 正式 | `127.0.0.1:19723` | `server/config/config.yaml` | `server/data/` |

配置文件可选。首次启动会创建数据目录和 SQLite 数据库，并运行数据库迁移。独立 HTTP API 从当前工作目录解析相对数据路径，桌面应用优先定位可执行文件附近的 `server/config`。

修改开发 API 端口后，单独运行 Vite 时请设置 `VITE_DEV_API_TARGET`。例如在 `frontend/.env.local` 中加入 `VITE_DEV_API_TARGET=http://127.0.0.1:19725`。

## 配置模型和存储

通常可以在「设置 → 模型管理」直接添加服务商和模型。需要修改端口、存储、并发限制，或在启动时预配置 GPT Image 和 Gemini 服务商时，可复制相应配置模板。[开发模板](../server/config/config.dev.example.yaml) · [正式模板](../server/config/config.example.yaml)

首次创建开发配置可以使用以下命令。在 PowerShell 中运行：

```powershell
Copy-Item server/config/config.dev.example.yaml server/config/config.dev.yaml
```

在 Bash 中运行：

```bash
cp server/config/config.dev.example.yaml server/config/config.dev.yaml
```

| 配置 | 用途 |
| --- | --- |
| `server.host`、`server.port`、`server.allow_origins` | HTTP 监听地址、端口和允许的跨域来源。 |
| `storage.database`、`storage.images` | SQLite 文件和图片目录。 |
| `generation.openai_base_url`、`generation.gemini_base_url` | 启动时预配置 GPT Image 和 Gemini 服务商的上游地址。 |
| `generation.openai_api_key`、`generation.gemini_api_key` | 启动时预配置服务商的密钥。配置中的值留空后，可使用环境变量。 |
| `generation.upstream_timeout` | 单次上游请求的等待上限，默认 `30m`。 |
| `generation.max_concurrent_tasks` | 工作台生成任务的并发上限，默认 `5`。达到上限后，后续任务进入队列。 |
| `generation.cost_per_image`、`credits.redeem_codes` | 内置模型的单张积分消耗，以及一次性兑换码及面额。支付服务尚未接入。 |

开发环境使用 `IMAGE_STUDIO_DEV_OPENAI_API_KEY` 和 `IMAGE_STUDIO_DEV_GEMINI_API_KEY`，正式环境使用 `IMAGE_STUDIO_OPENAI_API_KEY` 和 `IMAGE_STUDIO_GEMINI_API_KEY`。启动时预配置服务商需要同时提供相应的上游地址。配置了 Gemini 地址时，如果 Gemini 密钥留空，应用会尝试复用 OpenAI 密钥。已保存的同协议、同地址的服务商会沿用数据库中的配置，可在模型管理中更新。

### 本机 Codex

在运行 Image Studio 的机器上配置 Codex，然后在「设置 → 模型管理 → 添加本地服务」保存 Codex。Image Studio 从 `PATH` 查找 CLI，也可用 `IMAGE_STUDIO_CODEX_BIN` 指定原生可执行文件的绝对路径。

Image Studio 可以复用本机 Codex 的登录状态或 API 网关配置。也可在「本地 Codex → 编辑服务商」手动配置 GPT Image API。当没有配置可用的 GPT Image API 时，生成依赖 Codex 会话的生图工具权限。可用额度、生成结果和计费取决于上游。「同步模型」只添加尚未配置的 GPT Image 模型。[本机生图 API](api.md#本机-codex-生图)

## 构建与打包

从仓库根目录执行以下命令。桌面构建和打包需要 Wails CLI 与目标平台依赖。

```bash
# 构建桌面应用
wails3 task build

# 打包桌面应用。在 Windows 上生成 NSIS 安装包
wails3 task package

# 构建独立 HTTP API。输出文件名为 server，Windows 下为 server.exe
go build -o bin/ ./server/cmd/server
```

也可使用 `wails3 task build:server` 构建名为 `image-studio-server` 的独立可执行文件。使用 `go run ./server/cmd/server` 可以直接启动正式模式的 HTTP API。为独立服务指定配置文件时，使用 `-config <配置文件>`。

### Windows 安装与升级

- 在 Windows AMD64 上，默认输出为 `bin/image-studio-amd64-installer.exe`。构建脚本会按需准备 NSIS，默认按当前用户安装到 `%LOCALAPPDATA%\Programs\Image Studio`。
- 首次安装会创建 `server/config/config.yaml` 和图片目录。覆盖升级保留现有配置和 `server/data`。卸载时可选择是否一并删除数据，默认保留。
- 安装时会同时安装 Agent CLI `image-studio-cli.exe`，并把安装目录写入 PATH：按用户安装写入当前用户 PATH，按机器安装写入系统 PATH。卸载时会移除该条目。
- 安装向导可以注册常见图片格式的打开方式。正式版关闭窗口后驻留系统托盘，可以用托盘菜单退出应用。
- 如需全机安装，执行 `wails3 task package INSTALL_SCOPE=machine`。全机安装需要管理员权限，并需要保证使用应用的用户可以写入数据目录。

## 数据与访问范围

独立 API 和桌面内置 API 默认仅监听本机。应用没有内置用户登录或多租户隔离，建议保留回环监听。需要从其他设备访问时，请通过访问受控的网络，或在提供身份验证的反向代理后使用。CORS 配置只控制浏览器的跨域请求。

SQLite 和图片文件保存在 `storage` 指定的位置。服务商凭证也可能存储在 SQLite 中，应按敏感数据对待配置和数据库备份。生成时，提示词和必要的图片输入会发给所选模型服务商。灵感中心会从第三方来源读取示例。
