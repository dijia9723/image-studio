# HTTP API 概览

[返回项目首页](../README.md) · [运行与配置](setup.md)

开发环境默认监听 `http://127.0.0.1:19724`，正式环境默认监听 `http://127.0.0.1:19723`。启动开发服务后可通过下列命令检查连通性。

```bash
curl http://127.0.0.1:19724/api/health
```

以下是工作台的主要接口。部分图片接口直接返回文件或下载内容。[路由入口](../server/internal/router/router.go)

| 模块 | 常用接口 |
| --- | --- |
| 健康检查 | `GET /api/health` |
| 服务商 | `GET/POST /api/providers`、`PUT/DELETE /api/providers/:id`、`PUT /api/providers/order`、`POST /api/providers/:id/sync-models` |
| 模型 | `GET/POST /api/models`、`PUT/DELETE /api/models/:id`、`PUT /api/models/order`、`PATCH /api/models/:id/visibility` |
| 任务 | `GET/POST /api/tasks`、`GET/DELETE /api/tasks/:id`、`POST /api/tasks/:id/cancel`、`POST /api/tasks/:id/retry`、`POST /api/tasks/batch-edit` |
| 图片 | `GET/POST /api/images`、`GET /api/images/:id/file`、`POST /api/images/export-preview`、`GET/POST /api/images/:id/export`、`POST /api/images/export-batch` |
| 项目 | `GET/POST /api/projects`、`GET/POST /api/projects/:id/images`、`POST /api/projects/:id/images/import` |
| 积分与订单 | `GET /api/credits`、`GET /api/credits/logs`、`POST /api/credits/redeem`、`GET /api/orders` |

`PUT /api/models/order` 和 `PUT /api/providers/order` 接收 `{"ids":[...]}`，按数组顺序保存展示优先级，建议传入当前完整列表。模型列表先按服务商优先级分组，再按服务商内模型优先级排序；服务商列表按自身优先级返回。

## 多参考图生成

向 `POST /api/tasks` 发送 `multipart/form-data`，提交 `model_id`、`prompt`、`params` 和可选的 `project_id`。重复使用 `image` 文件字段，或统一使用 `image[]`。所有参考图按提交顺序进入同一个任务。工作台最多接受 5 张 PNG、JPEG 或 WebP，单张最大 20 MB，总计最大 40 MB。可选的 `mask` 适用于支持蒙版的模型，必须是与第一张参考图同尺寸的透明 PNG。

```bash
curl http://127.0.0.1:19724/api/tasks \
  -F 'model_id=-1' \
  -F 'prompt=保持第 1 张图的主体，参考第 2 张图的灯光' \
  -F 'params={}' \
  -F 'image=@subject.png' \
  -F 'image=@lighting.jpg'
```

CLI 可重复传入 `--image`，例如 `--image ./subject.png --image ./lighting.jpg`。

## 本机 Codex 生图

Image Studio 监听回环地址时，会注册 `/v1` 下的本机接口。添加并显示本机 Codex 模型后，可使用 `GET /v1/models` 确认模型 ID，然后向 `POST /v1/images/generations` 提交文生图请求。默认正式版地址为 `http://127.0.0.1:19723/v1`，也可在模型管理中查看实际地址。接口返回的图片位于 `data[].b64_json`。生成请求使用已配置的上游额度。

```powershell
Invoke-RestMethod http://127.0.0.1:19723/v1/images/generations `
  -Method Post -ContentType application/json `
  -Body '{"model":"gpt-image-2","prompt":"A white ceramic cup on a lavender backdrop","n":1}'
```

示例使用 `gpt-image-2`。请根据 `/v1/models` 的返回结果替换为已启用的模型 ID。[本机 Codex 配置](setup.md#本机-codex)
