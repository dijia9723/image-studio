<p align="center">
  <img src="frontend/public/image-studio-logo.png" alt="Image Studio 图标" width="96" />
</p>

<h1 align="center">Image Studio</h1>

<p align="center">连接自己的模型，在一个工作台生成、编辑和整理图片。</p>

<p align="center">
  <a href="https://syhappy.top">公司官网</a> ·
  <a href="https://github.com/dijia9723/image-studio/releases">下载桌面版</a> ·
  <a href="README.en.md">English</a> ·
  <a href="https://github.com/dijia9723/image-studio/issues">问题反馈</a>
</p>

---

## 界面预览

<p align="center">
  <img src="docs/images/workspace.png" alt="工作台" width="560" />
  <br />
  <em>生成工作台 — 文生图 / 参考图编辑 / 蒙版重绘</em>
</p>

<p align="center">
  <img src="docs/images/inspiration.png" alt="灵感中心" width="560" />
  <img src="docs/images/projects.png" alt="项目管理" width="560" />
</p>

<p align="center">
  <img src="docs/images/history.png" alt="任务管理" width="560" />
  <img src="docs/images/settings.png" alt="模型管理" width="560" />
</p>

---

## 操作截图

下面的截图对应一条完整的使用路径。你可以先在设置中接入模型，再回到工作台生成或编辑图片，最后到项目和任务页面整理、查看与导出结果。

### 1. 添加模型服务商

进入「设置 → 模型管理」，点击「添加服务商」，填写 API 地址和 API Key。保存后添加模型，并打开「显示中」开关，让模型出现在工作台的模型列表中。

<p align="center">
  <img src="docs/images/settings.png" alt="在模型管理中添加服务商和模型" width="760" />
</p>

### 2. 生成或编辑图片

返回「图片工作台」，选择「文生图」或「图片编辑」。在右侧生成设置中选择模型和输出参数，在提示词区域描述画面后点击「提交生成」。编辑已有图片时，可以拖入参考图，也可以使用画布上的蒙版工具进行局部重绘。

<p align="center">
  <img src="docs/images/workspace.png" alt="在图片工作台生成和编辑图片" width="760" />
</p>

### 3. 查看任务与导出结果

进入「任务管理」可以查看生成状态。已完成任务可直接查看和导出，失败任务可以重试。结果也会出现在素材库中，可继续编辑或批量导出。

<p align="center">
  <img src="docs/images/history.png" alt="在任务管理中查看、重试和导出任务" width="760" />
</p>

### 4. 按项目整理作品

进入「项目」新建作品集，或在工作台顶部切换当前项目。生成的图片会归入当前项目，方便按客户、主题或创作批次管理。

<p align="center">
  <img src="docs/images/projects.png" alt="按项目整理生成的图片" width="760" />
</p>

灵感中心的提示词浏览和一键带入工作台见 [灵感中心截图](docs/images/inspiration.png)。

## 功能概览

- **生成与编辑**：支持文生图、参考图编辑、蒙版局部重绘和批量编辑。尺寸、比例和 GIF 相关参数取决于所选模型。
- **连接模型**：支持 OpenAI GPT Image、Gemini、DashScope 原生（Qwen / 万相）、OpenAI 兼容接口，以及本机 Codex。
- **整理与导出**：查看导入和生成的图片，按项目归档，预览导出效果，支持单张和批量导出。
- **任务与灵感**：查看任务进度、取消排队任务、重试失败任务，也可以从灵感中心把第三方示例提示词带入工作台。
- **Agent CLI**：Windows 安装版会把 `image-studio-cli` 加入 PATH，其他 Agent 可以直接调用生图、编辑和任务查询能力。

---

## 快速开始

### 方式一：下载桌面版（推荐）

从 [GitHub Releases](https://github.com/dijia9723/image-studio/releases) 下载对应系统的安装包，双击即可安装。Windows 提供 NSIS 安装包，内置 WebView2。

### 方式二：浏览器运行

需要 **Go 1.26+、Node.js 22.12+、pnpm**。

```bash
# 克隆仓库
git clone https://github.com/dijia9723/image-studio.git
cd image-studio

# 终端 A — 启动后端 API（默认 127.0.0.1:19724）
go run ./server/cmd/server -dev

# 终端 B — 启动前端开发服务（默认 127.0.0.1:9245）
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend dev
```

浏览器打开 `http://127.0.0.1:9245`，Vite 会把 `/api` 请求代理到后端。

### 方式三：开发桌面版

需要先安装 Wails v3：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
# 将 wails3 加入 PATH 后执行
wails3 task dev
```

详细构建命令（Windows 安装包、独立 API、Docker 等）见 [运行与配置](docs/setup.md)。

---

## 使用指南

### 1. 配置模型服务商

打开 **设置 → 模型管理**，点击「添加服务商」：

| 协议 | 说明 | 典型上游地址 |
| --- | --- | --- |
| OpenAI | GPT Image 系列 | `https://api.openai.com/v1` |
| Google Gemini | Imagen / Gemini | 自动发现 |
| DashScope 原生 | 通义万相 / Qwen | `https://dashscope.aliyuncs.com/compatible-mode/v1` |
| OpenAI 兼容 | 任何兼容的第三方 | 按服务商提供的地址填写 |
| 本机 Codex | 调用本地 Codex CLI | 选择「添加本地服务」自动检测 |

填写 API Key 和上游地址后，点击「同步模型」拉取可用模型。勾选「显示」让模型出现在工作台列表中。

### 2. 生成第一张图片

回到 **图片工作台**，默认进入「文生图」模式：

1. 顶部标签选择 **文生图** 或 **图片编辑**
2. 右侧 **生成设置** 中选择模型、画面比例（1:1、3:4、16:9 等）、清晰度、质量、生成数量
3. 在 **提示词** 文本框中描述你想要的画面
4. 点击底部 **提交生成** 按钮
5. 等待任务完成，结果自动显示在中央画布区域

### 3. 图片编辑（参考图 + 蒙版重绘）

切换到 **图片编辑** 模式：

- **多参考图生成**：在「参考图」中一次选择或拖入最多 5 张图片，也可以在任务结果中多选后点击「用作参考图」。这些图片会按列表顺序用于同一次生成，可在提示词中说明每张图的用途。支持 PNG、JPEG、WebP，单张最大 20 MB，总计最大 40 MB，实际支持范围取决于所用模型。
- **整张图重绘**：不使用蒙版，直接提交，模型会参考原图进行风格/内容调整
- **局部重绘**：点击画布左上角的 ✏️ 进入蒙版模式，用鼠标在要修改的区域涂抹（滚轮/右下滑块调整笔刷大小），然后提交。蒙版区域内的内容会按提示词重新生成
- **批量编辑**：选中多张已有图片并点击「批量编辑」，为每张图分别创建编辑任务。

### 4. 灵感中心

**灵感中心** 汇聚了 Promptkoi、AIGC Hackers、PictCraft 等来源的提示词示例：

- 顶部筛选器切换来源和用途类别
- 点击「用到工作台」将提示词一键带入右侧工作台
- 支持搜索标题、标签、模型或提示词关键词

### 5. 项目管理

**项目** 页面用来按创作主题归档图片：

- 点击「新建项目」创建项目
- 在工作台右上角下拉切换当前项目
- 生成的图片自动归属当前项目
- 项目卡片显示文件数量和最后更新时间

### 6. 任务管理

**任务管理** 页面列出当前项目下的所有生成和导入记录：

- 标签页筛选：全部 / 进行中 / 已完成 / 失败 / 已取消 / 导入
- 进行中的任务可以**取消排队**
- 失败的任务可以**重试**
- 点击「查看」回到工作台预览图片
- 点击「导出」下载单张图片

### 7. 素材库 & 导出

- **素材库** 汇总所有项目的图片，支持按项目筛选
- 在工作台选中图片后，点击右上角 **编辑所选图片** 继续编辑，或 **导出所选** 批量下载
- 导出时可选择 PNG / JPEG / WebP 格式和输出尺寸

### 8. 桌面端特有功能

- **原生文件拖拽**：从 Windows 资源管理器拖入图片直接导入（不走 DOM File API，绕过 WebView2 限制）
- **系统托盘**：后台运行时可最小化到托盘
- **打开方式**：支持关联图片文件，右键 → 打开方式 → Image Studio 直接进入编辑

### 9. 生成偏好

**设置 → 生成偏好** 可以修改工作台的默认参数：

- 默认画面比例、清晰度、质量、格式
- 修改后立即生效并保存在本机

---

## 常用操作速查

| 你想做什么 | 在哪做 | 怎么操作 |
| --- | --- | --- |
| 用提示词生图 | 图片工作台 → 文生图 | 选模型 → 写提示词 → 提交 |
| 改一张已有的图 | 图片工作台 → 图片编辑 | 拖入原图 → 写提示词 → 提交 |
| 只改图片的一部分 | 图片工作台 → 图片编辑 | 拖入原图 → ✏️ 涂抹蒙版 → 提交 |
| 找灵感 | 灵感中心 | 浏览卡片 → 「用到工作台」 |
| 整理作品集 | 项目 | 新建项目 → 右上角切换 |
| 下载图片 | 工作台 / 任务管理 / 素材库 | 选中图片 → 导出 |
| 重试失败的生成 | 任务管理 | 失败标签 → 重试 |
| 换个模型试试 | 工作台右侧生成设置 | 模型下拉列表 |
| 配置新服务商 | 设置 → 模型管理 | 添加服务商 → 填 Key → 同步模型 |

---

## 项目结构

```
image-studio/
├── main.go                    # Wails 桌面入口
├── server/                    # Go 后端
│   ├── cmd/server/            # HTTP API 入口
│   ├── internal/
│   │   ├── modules/           # 业务模块（task / model / image / project / credit...）
│   │   ├── router/            # Gin 路由
│   │   └── model/             # SQLite 数据模型 & 迁移
│   └── config/                # YAML 配置
├── frontend/                  # React + Vite 前端
│   ├── src/
│   │   ├── pages/             # 页面（create / inspiration / projects / history / settings）
│   │   ├── components/        # 通用组件
│   │   ├── store/             # Zustand 状态
│   │   └── lib/               # 工具库 & API 客户端
│   └── public/                # 静态资源
├── build/                     # 各平台构建资源（Wails）
├── .trae/skills/image-studio/ # TRAE 自动加载的生图技能
├── skills/image-studio/       # 可直接交给 Codex 等工具的独立技能
└── docs/                      # 文档（setup.md / api.md）
```

---

## 技术栈

| 层 | 技术 |
| --- | --- |
| 桌面壳 | Wails v3 |
| 前端 | React · TypeScript · Vite · Tailwind CSS · Zustand |
| 后端 | Go · Gin · SQLite |
| 跨平台 | Windows (NSIS) · macOS (DMG) · Linux (AppImage) · Android · iOS |

---

## 文档与贡献

| 想了解什么 | 从这里开始 |
| --- | --- |
| 端口、配置、数据目录、构建和 Windows 安装 | [运行与配置](docs/setup.md) |
| HTTP API 与本机 Codex 生图接口 | [API 概览](docs/api.md) |
| 让其他 Agent 调用生图 CLI | [可交给 Codex 的独立技能](skills/image-studio/SKILL.md) |
| TRAE 自动加载的生图技能 | [.trae 技能入口](.trae/skills/image-studio/SKILL.md) |
| 开发、验证、提交 Issue 或 PR | [贡献指南](CONTRIBUTING.md) |
| 私下报告漏洞 | [安全政策](SECURITY.md) |

---

## 项目链接

- 公司官网：[syhappy.top](https://syhappy.top)
- GitHub 仓库：[dijia9723/image-studio](https://github.com/dijia9723/image-studio)
- 下载桌面版：[GitHub Releases](https://github.com/dijia9723/image-studio/releases)

## 许可证

项目源码的开源许可证待维护者确认。第三方灵感内容遵循各来源的许可说明。[灵感中心来源配置](frontend/src/pages/inspiration/catalog.ts)
