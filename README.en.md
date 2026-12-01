<p align="center">
  <img src="frontend/public/image-studio-logo.png" alt="Image Studio logo" width="96" />
</p>

<h1 align="center">Image Studio</h1>

<p align="center">
  <a href="https://syhappy.top">Company website</a> ·
  <a href="README.md">简体中文</a> ·
  <a href="https://github.com/dijia9723/image-studio/releases">Releases</a> ·
  <a href="https://github.com/dijia9723/image-studio/issues">Issues</a>
</p>

Image Studio is an AI image workspace for generating images, editing them with reference images or masks, and organizing the results into projects. It supports OpenAI GPT Image, Gemini, native DashScope APIs (Qwen and Wanxiang), OpenAI-compatible endpoints, and Codex running on the same machine.

## Screenshots

<p align="center">
  <img src="docs/images/workspace.png" alt="Image Studio workspace" width="760" />
</p>

<p align="center">
  <img src="docs/images/settings.png" alt="Model management" width="760" />
</p>

The [Chinese README](README.md#操作截图) includes step-by-step screenshots for provider setup, image generation, task export, and project organization.

## Get started

Check the Releases page for a desktop installer. To run from source, install Go 1.26+, Node.js 22.12+, and pnpm, then clone the repository. [GitHub Releases](https://github.com/dijia9723/image-studio/releases)

```bash
git clone https://github.com/dijia9723/image-studio.git
cd image-studio
```

Start the API in one terminal and the frontend in another. Run both from the repository root.

```bash
go run ./server/cmd/server -dev
```

```bash
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend dev
```

Open `http://127.0.0.1:9245`. The frontend proxies API requests to `http://127.0.0.1:19724`. For desktop development, stop both processes, install Wails and your platform’s WebView dependencies, then run `wails3 task dev`. [Desktop setup and packaging (Chinese)](docs/setup.md)

## Generate your first image

1. In Settings → Model Management (`设置 → 模型管理`), add a provider. Enter its API base URL and any required API key, or select `添加本地服务` to connect to Codex on the machine running Image Studio.
2. Add a model using your provider’s model ID and make sure it is visible in the workspace. If the model was added automatically, you can use it as is.
3. Select the model, enter a prompt, and submit. Preview the result, organize it in a project, or export it from the asset library.

The app stores workspace data locally. Prompts and input images used for generation are sent to the selected provider, whose access and billing rules apply. The HTTP API defaults to loopback and has no built-in user authentication. [Data and network access (Chinese)](docs/setup.md#数据与访问范围)

## Project resources

- [HTTP API (Chinese)](docs/api.md)
- [Contributing (Chinese)](CONTRIBUTING.md)
- [Security policy](SECURITY.md)
- [Company website](https://syhappy.top)

The project’s source code license is pending maintainer confirmation. Third-party inspiration content has its own sources and license notices. [Inspiration sources](frontend/src/pages/inspiration/catalog.ts)
