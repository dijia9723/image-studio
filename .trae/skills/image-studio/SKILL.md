---
name: "image-studio"
description: "通过 image-studio-cli 生成或编辑图片并返回本地文件路径。用户要求画图、生图、改图、海报、插画、封面，或需要按项目整理生成结果时使用。"
---

# Image Studio 生图

本技能通过本地 Image Studio 服务生成或编辑图片。所有操作使用 `image-studio-cli`，输出为固定 JSON，便于 Agent 解析。

此文件用于 TRAE 自动加载；需要直接交给 Codex 等工具时，使用 `skills/image-studio/SKILL.md`。

## 何时使用

- 用户要求生成图片、插画、海报、封面、图标或场景图。
- 用户提供参考图，要求改风格、换背景、改内容。
- 用户要求局部重绘或蒙版编辑。
- 需要把生成结果保存到当前工作区并返回文件路径。

## 准备

1. 确认服务正在运行：

   ```bash
   image-studio-cli health
   ```

2. 如果命令不存在，在仓库根目录构建：

   ```bash
   task build:cli
   # Windows 产物：bin/image-studio-cli.exe
   # 其他平台产物：bin/image-studio-cli
   ```

   也可以直接运行：

   ```bash
   go run ./server/cmd/cli health
   ```

   下文用 `image-studio-cli` 代指构建产物：Windows 为 `bin/image-studio-cli.exe`，其他平台为 `bin/image-studio-cli`。未加入 PATH 时请替换为实际路径。Windows 安装版会把 `image-studio-cli.exe` 安装到应用目录并加入 PATH，安装后通常可以直接运行。

3. 查看可用模型，优先选择 `visible` 和 `available` 都为 `true` 的模型；编辑图片时还需要 `supports_edit` 为 `true`：

   ```bash
   image-studio-cli models
   ```

服务地址默认探测 `127.0.0.1:19723` 和 `127.0.0.1:19724`。如端口不同，使用 `--api http://127.0.0.1:端口` 或环境变量 `IMAGE_STUDIO_API`。

## 项目分类规范（强制）

### 同一对话只创建一个项目

- 在**本对话第一次生图之前**，先创建或复用项目：

  ```bash
  image-studio-cli project ensure --name "产品海报-20261201-1430" --description "本次对话的海报生成"
  ```

- 从返回的 `data.project.id` 记录 `project_id`。本对话后续所有 `generate` 都使用同一个项目：

  ```bash
  image-studio-cli generate --project-id 12 --model "gpt-image-2.6-sunburst" --prompt "..." --out "./output"
  ```

- 不要为每张图片、每次生成或每次重试新建项目。一个对话对应一个项目分类。

### 新对话默认创建新项目

- 新对话不要复用历史对话的项目 ID 或项目名称。
- 默认使用包含对话唯一标识的项目名称，例如 `主题-YYYYMMDD-HHMM`。
- 如果 `project ensure` 返回 `created: false`，说明同名项目已存在；在新对话中应改用带唯一后缀的名称重新创建，避免混入旧对话的图片。
- 只有用户明确要求“继续之前的项目”时，才复用历史项目。

### 推荐命名

- 格式：`<对话主题>-<YYYYMMDD-HHMM>`。
- 名称应体现本次对话的主题，例如 `冬季新品海报-20261201-1430`。
- 用户明确指定项目名称时，优先使用用户的名称。

## 常用命令

### 文生图

```bash
image-studio-cli generate \
  --project-id 12 \
  --model "gpt-image-2.6-sunburst" \
  --prompt "白色陶瓷杯放在淡紫色背景上，柔和棚拍光" \
  --size 1024x1024 \
  --count 1 \
  --out "./output"
```

可用参数：

| 参数 | 说明 |
| --- | --- |
| `--project-id` | 已有项目 ID。首次对话先用 `project ensure` 获取。 |
| `--project` | 项目名称，不存在时自动创建。与 `--project-id` 二选一。 |
| `--model` | 模型 ID、显示名称或上游模型 ID。 |
| `--prompt` / `--prompt-file` | 提示词，二选一。长提示词建议用文件。 |
| `--size` | 例如 `1024x1024` 或 `auto`。 |
| `--count` | 生成数量 1-4。 |
| `--quality` | `auto`、`low`、`medium`、`high`。 |
| `--background` | `auto`、`transparent`、`opaque`。 |
| `--format` | `png`、`jpeg`、`webp`、`gif`、`base64`。 |
| `--compression` | JPEG/WebP 压缩质量 0-100。 |
| `--moderation` | `auto` 或 `low`。 |
| `--complexity` | `low`、`medium`、`high`。 |
| `--frames` / `--frame-duration` | GIF 帧数 2-16、每帧 20-2000 毫秒。 |
| `--out` | 图片保存目录，默认当前目录。 |
| `--no-wait` | 只创建任务，稍后用 `task wait` 获取结果。 |
| `--timeout` / `--interval` | 等待上限与轮询间隔，默认 30 分钟 / 2 秒。 |
| `--params` | 额外参数 JSON 对象，会与上面的参数合并。 |

### 参考图编辑

```bash
image-studio-cli generate \
  --project-id 12 \
  --model "gpt-image-2.6-sunburst" \
  --prompt "保持主体不变，改成傍晚暖色光线" \
  --image "./reference.png" \
  --out "./output"
```

### 蒙版局部重绘

蒙版必须是和参考图同尺寸的透明 PNG：

```bash
image-studio-cli generate \
  --project-id 12 \
  --model "gpt-image-2.6-sunburst" \
  --prompt "把涂抹区域替换为蓝色天空" \
  --image "./reference.png" \
  --mask "./mask.png" \
  --out "./output"
```

### 查询与等待任务

```bash
image-studio-cli task get 34
image-studio-cli task wait 34 --out "./output"
```

## 输出约定

成功时 stdout 输出：

```json
{
  "ok": true,
  "data": {
    "project": { "id": 12, "name": "产品海报-20261201-1430" },
    "model": { "id": -1, "name": "GPT Image 2.6 Sunburst" },
    "task": { "id": 34, "status": "succeeded", "image_ids": [56] },
    "images": [
      {
        "id": 56,
        "path": "F:\\workspace\\output\\example.png",
        "file_name": "example.png",
        "format": "png",
        "width": 1024,
        "height": 1024,
        "bytes": 123456
      }
    ]
  }
}
```

- 图片文件路径读取 `data.images[].path`，这是绝对路径。
- `task.image_ids` 只是服务端图片 ID，不是文件路径。
- `--no-wait` 时 `data.images` 为空，需要记录 `data.task.id`，稍后用 `task wait <id>` 获取图片。
- 失败时 stderr 输出 `{"ok":false,"error":{...}}`，进程以非 0 状态退出。

## 失败处理

- 进程非 0 退出或 `ok` 为 `false` 时，读取 `error.message`。
- 如果存在 `error.task`，向用户说明任务状态和 `error.task.error`。
- 模型不可用时，运行 `models` 并把 `available`/`supports_edit` 的实际情况告诉用户，不要盲目换模型重试。
- 积分不足时，提示用户在 Image Studio 中兑换或购买积分。
- 服务未启动时，提示用户启动 Image Studio，或询问正确的 `--api` 地址。
- 不要静默重试超过一次。重试仍失败时，把任务 ID 和错误信息返回给用户。

## 禁止事项

- 不要为同一对话中的每张图片创建新的项目分类。
- 不要在新对话中复用上一个对话的项目。
- 不要用 `--project` 和 `--project-id` 同时指定项目。
- 不要把 Base64 图片直接写入聊天回复或代码文件。
- 不要调用 `/v1/images/generations` 代替本 CLI；该接口不支持项目归类，也不返回本地任务记录。
