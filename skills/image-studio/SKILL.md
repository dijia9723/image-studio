---
name: "image-studio"
description: "调用 image-studio-cli 生成或编辑图片并返回本地文件路径。用于画图、生图、改图、海报、插画、封面、蒙版重绘，以及按项目整理生成结果。"
---

# Image Studio 生图技能

本文件是独立技能说明，可直接交给 Codex、Claude Code 或其他支持 `SKILL.md` / `AGENTS.md` 的 Agent。把整个文件复制到对应的技能目录或自定义指令中即可使用。

核心目标：调用本地 Image Studio 完成生图或改图，把结果保存到工作区，并返回绝对文件路径。

## 交给其他工具

- Codex：把本文件正文（去掉 YAML frontmatter）放入项目根目录的 `AGENTS.md`，或放到 Codex 的全局说明中。
- Claude Code：复制到 `.claude/skills/image-studio/SKILL.md`。
- 其他支持 `SKILL.md` 的 Agent：复制到对应的 skills 目录。
- 不支持技能目录的工具：直接把本文件内容作为系统提示或自定义指令。

## 0. 决策顺序

1. 先确认 `image-studio-cli` 可用。
2. 本对话第一次生图前，创建一个项目并记录 `project_id`。
3. 选择 `visible` 且 `available` 的模型；编辑图片时还需要 `supports_edit`。
4. 调用 `generate`，默认等待完成并自动下载图片。
5. 从 `data.images[].path` 读取结果并返回给用户。

## 1. 准备

### 命令行位置

Windows 安装版会把 `image-studio-cli.exe` 加入 PATH，通常可以直接运行：

```bash
image-studio-cli health
```

如果命令不存在：

- 仓库内构建后使用：`bin/image-studio-cli.exe`（Windows）或 `bin/image-studio-cli`（其他平台）。
- 或在仓库根目录直接运行：`go run ./server/cmd/cli ...`。
- 构建命令：`task build:cli`。

### 服务地址

默认依次探测：

- `http://127.0.0.1:19723`（正式版）
- `http://127.0.0.1:19724`（开发版）

端口不同时，使用 `--api http://127.0.0.1:端口`，或设置环境变量 `IMAGE_STUDIO_API`。

### 查看模型

```bash
image-studio-cli models
```

选择 `visible: true` 且 `available: true` 的模型。需要图片编辑时，确认 `supports_edit: true`。把模型 ID 或名称用于 `--model`。

## 2. 项目分类规范（强制）

### 同一对话只创建一个项目

- 在**本对话第一次生图之前**创建或复用项目：

  ```bash
  image-studio-cli project ensure --name "对话主题-20261201-1430" --description "本次对话的图片生成"
  ```

- 从返回的 `data.project.id` 记录 `project_id`。
- 本对话后续所有 `generate` 都使用同一个项目：

  ```bash
  image-studio-cli generate --project-id 12 --model "模型名称" --prompt "..." --out "./output"
  ```

- 不要为每张图片、每次生成或每次重试新建项目。

### 新对话默认创建新项目

- 新对话不要复用上一个对话的项目 ID 或项目名称。
- 使用带唯一标识的项目名称，例如 `<主题>-<YYYYMMDD-HHMM>`。
- 如果 `project ensure` 返回 `created: false`，说明同名项目已存在；新对话应换一个带唯一后缀的名称重新创建。
- 只有用户明确要求“继续之前的项目”时，才复用历史项目。

### 推荐命名

- 格式：`<对话主题>-<YYYYMMDD-HHMM>`。
- 示例：`冬季新品海报-20261201-1430`。
- 用户指定项目名称时，优先使用用户的名称。

## 3. 文生图

示例使用 bash 的 `\` 续行。PowerShell 中请写成一行，或把 `\` 换成反引号。

```bash
image-studio-cli generate \
  --project-id 12 \
  --model "gpt-image-2.6-sunburst" \
  --prompt "白色陶瓷杯放在淡紫色背景上，柔和棚拍光" \
  --size 1024x1024 \
  --count 1 \
  --out "./output"
```

成功后会等待任务完成，并把图片下载到 `--out` 目录，返回绝对路径。

## 4. 参考图编辑

```bash
image-studio-cli generate \
  --project-id 12 \
  --model "gpt-image-2.6-sunburst" \
  --prompt "保持主体不变，改成傍晚暖色光线" \
  --image "./reference.png" \
  --out "./output"
```

## 5. 蒙版局部重绘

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

## 6. 常用参数

| 参数 | 说明 |
| --- | --- |
| `--project-id` | 已有项目 ID，本对话后续生图复用。 |
| `--project` | 项目名称，不存在时自动创建；与 `--project-id` 二选一。 |
| `--model` | 模型 ID、显示名称或上游模型 ID。 |
| `--prompt` / `--prompt-file` | 提示词，二选一。长提示词建议用文件，避免命令行转义问题。 |
| `--size` | 例如 `1024x1024` 或 `auto`。 |
| `--count` | 生成数量 1-4。 |
| `--quality` | `auto`、`low`、`medium`、`high`。 |
| `--background` | `auto`、`transparent`、`opaque`。 |
| `--format` | `png`、`jpeg`、`webp`、`gif`、`base64`。 |
| `--compression` | JPEG/WebP 压缩质量 0-100。 |
| `--moderation` | `auto` 或 `low`。 |
| `--complexity` | `low`、`medium`、`high`。 |
| `--frames` / `--frame-duration` | GIF 帧数 2-16、每帧 20-2000 毫秒。 |
| `--image` | 参考图路径，填写后进入图片编辑。 |
| `--mask` | 蒙版 PNG 路径，必须配合 `--image`。 |
| `--out` | 图片保存目录，默认当前目录。 |
| `--no-wait` | 只创建任务，稍后用 `task wait` 获取结果。 |
| `--timeout` / `--interval` | 等待上限与轮询间隔，默认 30 分钟 / 2 秒。 |
| `--params` | 额外参数 JSON 对象，会与上面的参数合并。 |
| `--api` | 指定服务地址。 |

## 7. 任务查询与继续等待

```bash
image-studio-cli task get 34
image-studio-cli task wait 34 --out "./output"
```

`generate --no-wait` 只返回任务 ID。记录 `data.task.id`，稍后用 `task wait <id> --out <目录>` 下载结果。

## 8. 其他命令

```bash
image-studio-cli health
image-studio-cli models
image-studio-cli project list
image-studio-cli project create --name "项目名" --description "说明"
image-studio-cli project ensure --name "项目名"
```

## 9. 输出契约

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
- `--no-wait` 时 `data.images` 为空。
- `project ensure` 返回 `data.created`，表示是否新建了项目。

失败时 stderr 输出，并以非 0 状态退出：

```json
{
  "ok": false,
  "error": {
    "message": "错误说明",
    "task": {
      "id": 34,
      "status": "failed",
      "error": "上游返回的错误"
    }
  }
}
```

## 10. 失败处理

- 进程非 0 退出或 `ok` 为 `false` 时，读取 `error.message`。
- 如果存在 `error.task`，把任务状态和 `error.task.error` 告诉用户。
- 模型不可用时，运行 `models` 并说明 `available` / `supports_edit` 的实际情况，不要盲目换模型重试。
- 积分不足时，提示用户在 Image Studio 中兑换或购买积分。
- 服务未启动时，提示用户启动 Image Studio，或询问正确的 `--api` 地址。
- 不要静默重试超过一次。仍失败时返回任务 ID 和错误信息。

## 11. 禁止事项

- 不要为同一对话中的每张图片创建新的项目分类。
- 不要在新对话中复用上一个对话的项目。
- 不要同时指定 `--project` 和 `--project-id`。
- 不要把 Base64 图片直接写入聊天回复或代码文件。
- 不要调用 `/v1/images/generations` 代替本 CLI；该接口不支持项目归类，也不返回本地任务记录。

## 12. 执行前自检

- [ ] `image-studio-cli health` 成功。
- [ ] 已为本次对话确定唯一项目，并记录 `project_id`。
- [ ] 模型 `visible` 且 `available`；编辑时 `supports_edit`。
- [ ] 所有生图复用同一个 `--project-id`。
- [ ] 从 `data.images[].path` 获取结果路径。
- [ ] 失败时向用户返回 `error.message` 和任务状态。
