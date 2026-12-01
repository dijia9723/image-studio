package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"
)

func runTask(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: task get <id> | task wait <id> [--out DIR]")
	}
	switch args[0] {
	case "get":
		return runTaskGet(args[1:])
	case "wait":
		return runTaskWait(args[1:])
	default:
		return fmt.Errorf("未知 task 子命令 %q", args[0])
	}
}

func runTaskGet(args []string) error {
	id, rest, err := taskIDArgument(args)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("task get", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	api := flags.String("api", "", "服务地址，默认自动探测本机端口")
	if err := flags.Parse(rest); err != nil {
		return err
	}
	baseURL, err := resolveBaseURL(*api)
	if err != nil {
		return err
	}
	task, err := newClient(baseURL).getTask(context.Background(), id)
	if err != nil {
		return err
	}
	return printSuccess(map[string]any{
		"api":  baseURL,
		"task": task,
	})
}

func runTaskWait(args []string) error {
	id, rest, err := taskIDArgument(args)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("task wait", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	api := flags.String("api", "", "服务地址，默认自动探测本机端口")
	outDir := flags.String("out", ".", "生成图片保存目录")
	timeout := flags.Duration("timeout", 30*time.Minute, "等待任务完成的最长时间")
	interval := flags.Duration("interval", 2*time.Second, "轮询任务状态的间隔")
	if err := flags.Parse(rest); err != nil {
		return err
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

	task, err := client.waitTask(ctx, id, *timeout, *interval)
	if err != nil {
		return err
	}
	images, err := client.downloadTaskImages(ctx, task, *outDir)
	if err != nil {
		return err
	}
	return printSuccess(map[string]any{
		"api":    baseURL,
		"task":   task,
		"images": images,
	})
}

func taskIDArgument(args []string) (int64, []string, error) {
	if len(args) == 0 {
		return 0, nil, fmt.Errorf("请提供任务 ID，例如 task wait 12")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id < 1 {
		return 0, nil, fmt.Errorf("任务 ID 必须是正整数，收到 %q", args[0])
	}
	return id, args[1:], nil
}
