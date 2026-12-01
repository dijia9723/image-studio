# 贡献指南

欢迎提交问题、改进建议、文档和代码。中文和英文都可以。

## 提交问题或建议

先搜索是否已有相关讨论。报告 Bug 时，请注明版本或提交号、操作系统、运行方式、复现步骤和实际结果。涉及生成时，也请提供服务商类型和模型 ID。建议新功能时，请描述具体使用场景和期望结果。[查看或创建 Issue](https://github.com/dijia9723/image-studio/issues)

上传日志或截图前，请移除 API Key、兑换码、用户图片和其他敏感数据。安全问题请通过私密渠道报告。[安全政策](SECURITY.md)

## 本地开发与验证

按 README 启动浏览器开发环境或桌面应用。`frontend/src` 是工作台界面，`server/internal/modules` 按业务拆分后端代码，`server/tests` 包含 API 集成测试。[源码运行步骤](README.md#从源码运行)

按改动范围运行以下命令，并在 PR 中写明验证结果。

```bash
# 后端测试
go test ./server/...

# 前端类型检查和生产构建
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend build

# 构建前端后，在具备桌面构建依赖的环境中运行全仓测试
go test ./...
```

提交前对修改的 Go 文件运行 `gofmt`。测试服务商集成时，优先使用模拟上游和合成图片。涉及界面、数据迁移或用户配置的改动，请描述对应的验证场景。

## 提交 Pull Request

1. 从 `main` 创建分支，聚焦一个问题或功能。
2. 说明改动的原因、验证步骤及结果。如有相关 Issue，请附上编号。
3. 界面改动可附脱敏截图。涉及配置、API 或安装步骤时，请同步更新对应文档。
