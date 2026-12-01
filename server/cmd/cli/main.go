package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

// taskFailure 携带失败任务，便于 Agent 直接读取状态与错误信息。
type taskFailure struct {
	Task   Task
	Reason string
}

func (e *taskFailure) Error() string { return e.Reason }

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "health":
		err = runHealth(os.Args[2:])
	case "models":
		err = runModels(os.Args[2:])
	case "project":
		err = runProject(os.Args[2:])
	case "generate", "gen":
		err = runGenerate(os.Args[2:])
	case "task":
		err = runTask(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		err = fmt.Errorf("未知命令 %q，运行 image-studio-cli help 查看用法", os.Args[1])
	}

	if err == nil || errors.Is(err, flag.ErrHelp) {
		return
	}
	writeError(err)
	os.Exit(1)
}

func printSuccess(data any) error {
	payload := struct {
		OK   bool `json:"ok"`
		Data any  `json:"data"`
	}{OK: true, Data: data}
	return encode(os.Stdout, payload)
}

func writeError(err error) {
	detail := map[string]any{"message": err.Error()}
	var failure *taskFailure
	if errors.As(err, &failure) {
		detail["task"] = failure.Task
	}
	_ = encode(os.Stderr, map[string]any{"ok": false, "error": detail})
}

func encode(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func usage() {
	fmt.Fprint(os.Stdout, `image-studio-cli：供其他 Agent 调用的本地生图命令行

用法:
  image-studio-cli health [--api URL]
  image-studio-cli models [--all] [--api URL]
  image-studio-cli project list [--api URL]
  image-studio-cli project create --name NAME [--description TEXT] [--api URL]
  image-studio-cli project ensure --name NAME [--description TEXT] [--api URL]
  image-studio-cli generate --project-id ID --model MODEL --prompt TEXT [flags]
  image-studio-cli generate --project NAME --model MODEL --prompt TEXT [flags]
  image-studio-cli task get <id> [--api URL]
  image-studio-cli task wait <id> [--out DIR] [--api URL]

项目规范:
  同一对话只创建一个项目；首次生图前用 project ensure 创建并记录 project.id，
  后续生图复用该 project-id。新对话默认使用新的项目名称创建新项目。

服务地址:
  默认依次探测 http://127.0.0.1:19723 和 http://127.0.0.1:19724，
  也可用 --api 或环境变量 IMAGE_STUDIO_API 指定。

输出:
  成功: {"ok":true,"data":...}
  失败: {"ok":false,"error":{"message":"...","task":{...}}}，并以非 0 状态退出。
`)
}
