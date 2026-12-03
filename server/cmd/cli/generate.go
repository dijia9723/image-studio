package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func runGenerate(args []string) error {
	flags := flag.NewFlagSet("generate", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)

	api := flags.String("api", "", "服务地址，默认自动探测本机端口")
	projectName := flags.String("project", "", "项目名称，不存在时自动创建（与 --project-id 二选一）")
	projectID := flags.Int64("project-id", 0, "已有项目 ID（与 --project 二选一）")
	projectDescription := flags.String("project-description", "", "创建项目时使用的描述")
	model := flags.String("model", "", "模型 ID、显示名称或上游模型 ID")
	prompt := flags.String("prompt", "", "提示词")
	promptFile := flags.String("prompt-file", "", "从文件读取提示词（与 --prompt 二选一）")
	paramsRaw := flags.String("params", "", "额外生成参数 JSON 对象，会与下面的参数合并")
	size := flags.String("size", "", "尺寸，例如 1024x1024 或 auto")
	count := flags.Int("count", 0, "生成数量 1-4")
	quality := flags.String("quality", "", "质量：auto/low/medium/high")
	background := flags.String("background", "", "背景：auto/transparent/opaque")
	format := flags.String("format", "", "输出格式：png/jpeg/webp/gif/base64")
	compression := flags.Int("compression", -1, "JPEG/WebP 压缩质量 0-100")
	moderation := flags.String("moderation", "", "审核强度：auto/low")
	complexity := flags.String("complexity", "", "复杂度：low/medium/high")
	frames := flags.Int("frames", 0, "GIF 帧数 2-16")
	frameDuration := flags.Int("frame-duration", 0, "GIF 每帧时长 20-2000 毫秒")
	var imagePaths []string
	flags.Func("image", "参考图路径，可重复指定", func(path string) error {
		if path != "" {
			imagePaths = append(imagePaths, path)
		}
		return nil
	})
	maskPath := flags.String("mask", "", "蒙版 PNG 路径，需与第一张参考图同尺寸")
	outDir := flags.String("out", ".", "生成图片保存目录")
	noWait := flags.Bool("no-wait", false, "只创建任务，不等待完成")
	timeout := flags.Duration("timeout", 30*time.Minute, "等待任务完成的最长时间")
	interval := flags.Duration("interval", 2*time.Second, "轮询任务状态的间隔")

	if err := flags.Parse(args); err != nil {
		return err
	}

	promptText, err := readPrompt(*prompt, *promptFile)
	if err != nil {
		return err
	}
	if *maskPath != "" && len(imagePaths) == 0 {
		return fmt.Errorf("--mask 必须配合 --image 使用")
	}
	if *timeout <= 0 {
		return fmt.Errorf("--timeout 必须大于 0")
	}
	if *interval <= 0 {
		return fmt.Errorf("--interval 必须大于 0")
	}

	baseURL, err := resolveBaseURL(*api)
	if err != nil {
		return err
	}
	client := newClient(baseURL)
	ctx := context.Background()

	selectedModel, err := client.resolveModel(ctx, *model)
	if err != nil {
		return err
	}
	params, err := buildParams(flags, *paramsRaw, *size, *count, *quality, *background, *format, *compression, *moderation, *complexity, *frames, *frameDuration)
	if err != nil {
		return err
	}
	project, created, err := resolveProject(ctx, client, *projectName, *projectID, *projectDescription)
	if err != nil {
		return err
	}

	task, err := client.createTask(ctx, project.ID, selectedModel.ID, promptText, params, imagePaths, *maskPath)
	if err != nil {
		return err
	}

	result := map[string]any{
		"api":             baseURL,
		"project":         project,
		"project_created": created,
		"model":           selectedModel,
		"task":            task,
		"images":          []ImageResult{},
	}
	if *noWait {
		return printSuccess(result)
	}

	finalTask, err := client.waitTask(ctx, task.ID, *timeout, *interval)
	if err != nil {
		return err
	}
	images, err := client.downloadTaskImages(ctx, finalTask, *outDir)
	if err != nil {
		return err
	}
	result["task"] = finalTask
	result["images"] = images
	return printSuccess(result)
}

func readPrompt(prompt, promptFile string) (string, error) {
	text := strings.TrimSpace(prompt)
	file := strings.TrimSpace(promptFile)
	if text != "" && file != "" {
		return "", fmt.Errorf("--prompt 与 --prompt-file 只能选一个")
	}
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("无法读取提示词文件 %s: %w", file, err)
		}
		text = strings.TrimSpace(string(data))
	}
	if text == "" {
		return "", fmt.Errorf("请用 --prompt 或 --prompt-file 提供提示词")
	}
	return text, nil
}

func resolveProject(ctx context.Context, client *Client, name string, id int64, description string) (Project, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" && id == 0 {
		return Project{}, false, fmt.Errorf("请用 --project 或 --project-id 指定项目；同一对话只创建一个项目")
	}
	if name != "" && id != 0 {
		return Project{}, false, fmt.Errorf("--project 与 --project-id 只能选一个")
	}
	if id != 0 {
		if id < 1 {
			return Project{}, false, fmt.Errorf("--project-id 必须是正整数")
		}
		project, err := client.findProject(ctx, id)
		return project, false, err
	}
	return client.ensureProject(ctx, name, strings.TrimSpace(description))
}

func buildParams(flags *flag.FlagSet, raw, size string, count int, quality, background, format string, compression int, moderation, complexity string, frames, frameDuration int) (string, error) {
	values := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &values); err != nil {
			return "", fmt.Errorf("--params 必须是 JSON 对象: %w", err)
		}
		if values == nil {
			values = map[string]any{}
		}
	}

	set := map[string]bool{}
	flags.Visit(func(item *flag.Flag) {
		set[item.Name] = true
	})
	if set["size"] && size != "" {
		values["size"] = size
	}
	if set["count"] && count > 0 {
		values["count"] = count
	}
	if set["quality"] && quality != "" {
		values["quality"] = quality
	}
	if set["background"] && background != "" {
		values["background"] = background
	}
	if set["format"] && format != "" {
		values["format"] = format
	}
	if set["compression"] && compression >= 0 {
		values["compression"] = compression
	}
	if set["moderation"] && moderation != "" {
		values["moderation"] = moderation
	}
	if set["complexity"] && complexity != "" {
		values["complexity"] = complexity
	}
	if set["frames"] && frames > 0 {
		values["frame_count"] = frames
	}
	if set["frame-duration"] && frameDuration > 0 {
		values["frame_duration_ms"] = frameDuration
	}
	if _, ok := values["count"]; !ok {
		values["count"] = 1
	}

	encoded, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
