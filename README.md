# Image Studio

[![GitHub](https://img.shields.io/badge/GitHub-dijia9723/image--studio-181717?logo=github)](https://github.com/dijia9723/image-studio)

基于生图大模型的图片编辑工作台。支持导入模型服务商与模型参数，在工作台完成生图、编辑、批量处理，并对生成的图片进行下载与导出。

仓库地址：<https://github.com/dijia9723/image-studio>

应用基于 Wails v3 构建，可同时以**桌面应用**和**HTTP 服务端**两种形态运行：桌面模式通过 Wails 提供原生窗口与保存对话框，服务端模式只启动 Gin HTTP 服务，前端构建产物会被嵌入二进制。

## 功能

- **生成工作台**：文生图、图生图、蒙版局部重绘、批量编辑，支持尺寸、比例、GIF 帧数等参数。
- **灵感中心**：内置提示词与风格示例，可一键带入工作台。
- **素材库**：管理本地导入与生成的图片，支持单张/批量导出。
- **项目**：按项目组织图片，支持导入、添加与移除。
- **任务管理**：查看任务状态、取消排队任务、失败重试，防止重复提交。
- **模型管理**：按「服务商 → 模型」组织配置，支持 OpenAI GPT Image、Gemini、DashScope 原生（Qwen / 万相）、OpenAI 兼容接口和本地 Codex。
- **积分**：内置模型创建任务时预扣积分，失败或取消时退还；支持本地配置的一次性兑换码。

## 技术栈

| 层 | 技术 |
| --- | --- |
| 桌面容器 | Wails v3 |
| 后端 | Go 1.26、Gin、GORM |
| 数据库 | SQLite（纯 Go 驱动 `glebarez/sqlite`） |
| 前端 | React 19、TypeScript、Vite 8 |
| UI | Tailwind CSS 4、Radix UI、lucide-react、sonner |
| 状态管理 | Zustand |
| 构建 | Task（Taskfile）、pnpm |

## 目录结构

```
image-studio/
├── main.go                  # 桌面模式入口（Wails + 内嵌 HTTP 服务）
├── go.mod
├── Taskfile.yml             # 构建、打包、服务端模式等任务
├── build/                   # Wails 平台构建配置与打包脚本
├── docs/                    # 需求与配置说明
├── server/
│   ├── cmd/server/main.go   # 服务端模式入口（纯 HTTP）
│   ├── config/              # config.yaml 与 config.dev.yaml（本地，不入库）及模板
│   ├── data/                # SQLite 数据库与图片（不入库）
│   ├── internal/
│   │   ├── bootstrap/       # 配置加载、依赖初始化
│   │   ├── config/          # 配置结构与默认值
│   │   ├── model/           # 数据模型与迁移
│   │   ├── modules/         # credit / image / model / order / project / task
│   │   ├── router/          # 路由与中间件
│   │   └── shared/          # 日志、响应、错误码
│   ├── shared/savedialog/   # 桌面端保存对话框注入点
│   └── tests/               # 关键流程集成测试
└── frontend/
    ├── src/
    │   ├── pages/           # create / inspiration / assets / projects / history / settings
    │   ├── components/      # 布局与基础 UI 组件
    │   ├── api/             # 接口封装
    │   ├── store/           # Zustand 状态
    │   └── routes/          # 路由与导航
    └── vite.config.ts       # 开发服务器将 /api 代理到 127.0.0.1:19724
```

## 快速开始

### 环境要求

- Go 1.26+
- Node.js 22+ 与 pnpm
- [Task](https://taskfile.dev/)（可选；也可直接用 `wails3 task` 调用同一套任务）
- Wails v3 CLI（构建桌面应用时需要）
- 各平台 WebView 依赖（Windows 为 WebView2）

### 1. 准备配置

```bash
cp server/config/config.dev.example.yaml server/config/config.dev.yaml
```

按需填写 `generation.openai_api_key`、`generation.gemini_api_key`，或通过环境变量注入：

```bash
IMAGE_STUDIO_DEV_OPENAI_API_KEY=sk-xxx
IMAGE_STUDIO_DEV_GEMINI_API_KEY=xxx
```

首次启动会自动创建数据库、图片目录并执行迁移。

### 2. 启动

```bash
# 桌面应用（开发模式，带热重载）
wails3 task dev

# 仅启动开发环境的 HTTP 服务端
wails3 task run:server DEV=true

# 仅开发前端（默认 http://127.0.0.1:9245，/api 代理到 19724）
pnpm --dir frontend dev
```

| 环境 | 应用名称 | 本地 API | 配置文件 | 数据目录 |
| --- | --- | --- | --- | --- |
| 开发 | Image Studio dev | `127.0.0.1:19724` | `server/config/config.dev.yaml` | `server/data-dev` |
| 正式 | Image Studio | `127.0.0.1:19723` | `server/config/config.yaml` | `server/data` |

桌面端读取当前环境配置中的 API 端口。修改开发 API 端口后，在单独运行 Vite 时用 `VITE_DEV_API_TARGET` 指向该端口。仅启动正式环境服务端使用 `wails3 task run:server`。

## 构建与打包

```bash
wails3 task build          # 构建当前平台桌面应用
wails3 task package        # 生成 Windows 安装包（NSIS，默认按用户安装）
wails3 task build:server   # 构建无 GUI 的服务端二进制（bin/image-studio-server）
wails3 task build:docker   # 构建服务端 Docker 镜像
wails3 task run:docker     # 构建并运行镜像（默认映射 8080 端口）
```

### Windows 安装包

`wails3 task package` 会生成 `bin/image-studio-amd64-installer.exe`。运行后可按向导选择安装目录，默认安装到 `%LOCALAPPDATA%\Programs\Image Studio`，无需管理员权限。

首次打包会自动下载便携版 NSIS 到 `.tools/nsis`（无需管理员权限），后续打包直接复用；无需单独安装 go-task 或 NSIS。

- **首次安装**：写入程序文件，并从 `server/config/config.example.yaml` 生成 `server/config/config.yaml`，同时创建 `server/data/images` 目录。
- **覆盖升级**：沿用上一次的安装目录（记录在卸载注册表中），更新程序文件、配置模板和 README，但**不会覆盖已有的 `config.yaml`，也不会清空 `server/data`**；数据库结构由应用启动时自动迁移。
- **卸载**：只删除程序文件，询问是否同时删除本地配置和图片数据，默认保留。

简体中文安装向导提供图片格式选择。首次安装默认勾选 `.png`、`.jpg`、`.jpeg`、`.webp` 和 `.gif`，覆盖升级保留上次的选择。勾选完成页的「设置为默认打开方式」后，可在 Windows 设置中确认各格式的默认应用。

安装版读写安装目录下的 `server/data`。应用启动时优先按可执行文件所在目录定位配置和数据。

关闭正式版窗口会将应用隐藏到系统托盘。左键点击托盘图标可恢复窗口，右键菜单可导入图片、打开素材库和任务管理、进入设置或退出应用。勾选「开机自启（登录后驻留托盘）」后，Windows 会在当前用户登录时启动应用。

如需全机安装：

```bash
wails3 task package INSTALL_SCOPE=machine
```

全机安装需要管理员权限，且应用数据保存在安装目录，请确保普通用户对该目录有写入权限。

## 配置说明

正式版配置字段可参考 [config.example.yaml](server/config/config.example.yaml)，开发版字段相同。正式版使用 `IMAGE_STUDIO_OPENAI_API_KEY` 和 `IMAGE_STUDIO_GEMINI_API_KEY` 注入凭证。

| 配置 | 说明 |
| --- | --- |
| `server.host` / `server.port` | HTTP 监听地址，默认 `127.0.0.1:19723` |
| `server.allow_origins` | 允许的跨域来源 |
| `storage.database` / `storage.images` | SQLite 与图片存储路径 |
| `generation.cost_per_image` | 内置模型每张消耗的积分 |
| `generation.openai_base_url` / `openai_api_key` | 内置 GPT Image 凭证，可指向兼容网关 |
| `generation.gemini_base_url` / `gemini_api_key` | 内置 Gemini 凭证 |
| `generation.upstream_timeout` | 单次上游生成请求的最长等待时间 |
| `generation.max_concurrent_tasks` | 工作台任务并发数，默认 `5`，超出后按提交顺序排队 |
| `credits.redeem_codes` | 一次性兑换码及面额 |

自定义模型不消耗工作台积分，费用由上游账户承担；其 API Key 在「设置 → 模型管理」中按服务商填写。

### 本地 Codex 生图

在运行 Image Studio 的机器上安装并登录 Codex CLI，确认当前 Codex 配置能使用内置生图工具。然后在「设置 → 模型管理 → 添加本地服务」中保存 Codex，工作台会自动出现「本地 Codex」下的「GPT Image 2」。Image Studio 通过开源的 Codex App Server 复用本机登录和上游配置，无需在模型管理填写密钥。CLI 须能从 `PATH` 找到，也可通过 `IMAGE_STUDIO_CODEX_BIN` 指定原生可执行文件的绝对路径。 [Codex CLI 源码](https://github.com/openai/codex) · [App Server 文档](https://learn.chatgpt.com/docs/app-server)

工作台支持文生图和参考图编辑，输出 PNG。画面比例作为提示传给 Codex，最终尺寸由上游决定。生成会使用当前 Codex 提供方的权限、额度和计费规则。如果当前会话只配置了 API Key 且没有内置生图工具，请使用有生图权限的 ChatGPT 登录。

本地 Codex 支持编辑以 `gpt-image-` 开头的模型 ID。每个模型都可独立显示或隐藏。「同步模型」从 Codex CLI 读取目录，只添加尚未配置的 GPT Image 模型。

Image Studio 自动复用本机 Codex 配置中带 API Key 的网关。工作台和本机 API 都会把所选模型 ID 发给该上游。也可在「本地 Codex → 编辑服务商」手动配置 GPT Image API。自动复用从本机读取文件存储的 API Key 或网关配置的密钥，密钥留在进程内存中。没有可复用网关时，使用 Codex 内置生图工具的 `gpt-image-2`。

添加并显示模型后，本机脚本也可以使用 `GET /v1/models` 和 `POST /v1/images/generations`。Base URL 显示在模型管理中，正式版默认是 `http://127.0.0.1:19723/v1`。接口要求 Image Studio 监听回环地址，返回的图片位于 `data[].b64_json`。

```powershell
Invoke-RestMethod http://127.0.0.1:19723/v1/images/generations `
  -Method Post -ContentType application/json `
  -Body '{"model":"gpt-image-2","prompt":"A white ceramic cup on a lavender backdrop","n":1}'
```

## API 概览

所有接口位于 `/api` 下，返回统一响应结构：

| 模块 | 路径 |
| --- | --- |
| 健康检查 | `GET /api/health` |
| 积分 | `GET /api/credits`、`GET /api/credits/logs`、`POST /api/credits/redeem` |
| 服务商 | `GET/POST /api/providers`、`PUT/DELETE /api/providers/:id` |
| 模型 | `GET/POST /api/models`、`PUT/DELETE /api/models/:id`、`PATCH /api/models/:id/visibility` |
| 任务 | `GET/POST /api/tasks`、`GET/DELETE /api/tasks/:id`、`POST /api/tasks/:id/cancel`、`POST /api/tasks/:id/retry`、`POST /api/tasks/batch-edit` |
| 图片 | `GET /api/images`、`GET /api/images/:id`、`GET /api/images/:id/file`、`GET/POST /api/images/:id/export`、`POST /api/images/export-batch` |
| 项目 | `GET/POST /api/projects`、`DELETE /api/projects/:id`、`GET/POST /api/projects/:id/images`、`POST /api/projects/:id/images/import` |
| 订单 | `GET /api/orders` |

## 测试

```bash
go test ./...
```

集成测试位于 `server/tests`，覆盖接口、批量图片、导出、项目导入、服务商配置与跨域等关键流程。

## 说明

- 本地配置 `config.yaml`、`config.dev.yaml` 和数据目录 `server/data/`、`server/data-dev/` 已加入 `.gitignore`。
- 购买与支付尚未接入真实支付服务，订单仅支持查询；运营兑换码在本地配置中登记。
