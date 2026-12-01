package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
)

func runHealth(args []string) error {
	flags := flag.NewFlagSet("health", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	api := flags.String("api", "", "服务地址，默认自动探测本机端口")
	if err := flags.Parse(args); err != nil {
		return err
	}
	baseURL, err := resolveBaseURL(*api)
	if err != nil {
		return err
	}
	client := newClient(baseURL)
	var health struct {
		Status string `json:"status"`
		App    string `json:"app"`
	}
	if err := client.getJSON(context.Background(), "/api/health", &health); err != nil {
		return fmt.Errorf("无法连接 %s: %w", baseURL, err)
	}
	return printSuccess(map[string]any{
		"api":    baseURL,
		"status": health.Status,
		"app":    health.App,
	})
}

func runModels(args []string) error {
	flags := flag.NewFlagSet("models", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	api := flags.String("api", "", "服务地址，默认自动探测本机端口")
	all := flags.Bool("all", false, "包含未在模型管理中显示的模型")
	if err := flags.Parse(args); err != nil {
		return err
	}
	baseURL, err := resolveBaseURL(*api)
	if err != nil {
		return err
	}
	client := newClient(baseURL)
	models, err := client.listModels(context.Background())
	if err != nil {
		return err
	}
	if !*all {
		visible := make([]Model, 0, len(models))
		for _, item := range models {
			if item.Visible {
				visible = append(visible, item)
			}
		}
		models = visible
	}
	return printSuccess(map[string]any{
		"api":    baseURL,
		"models": models,
	})
}

func runProject(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法: project list | project create --name NAME | project ensure --name NAME")
	}
	switch args[0] {
	case "list":
		return runProjectList(args[1:])
	case "create":
		return runProjectCreate(args[1:])
	case "ensure":
		return runProjectEnsure(args[1:])
	default:
		return fmt.Errorf("未知 project 子命令 %q", args[0])
	}
}

func runProjectList(args []string) error {
	flags := flag.NewFlagSet("project list", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	api := flags.String("api", "", "服务地址，默认自动探测本机端口")
	if err := flags.Parse(args); err != nil {
		return err
	}
	baseURL, err := resolveBaseURL(*api)
	if err != nil {
		return err
	}
	client := newClient(baseURL)
	projects, err := client.listProjects(context.Background())
	if err != nil {
		return err
	}
	return printSuccess(map[string]any{
		"api":      baseURL,
		"projects": projects,
	})
}

func projectFlags(name string) (*flag.FlagSet, *string, *string, *string) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	api := flags.String("api", "", "服务地址，默认自动探测本机端口")
	projectName := flags.String("name", "", "项目名称")
	description := flags.String("description", "", "项目描述，仅创建时使用")
	return flags, api, projectName, description
}

func runProjectCreate(args []string) error {
	flags, api, name, description := projectFlags("project create")
	if err := flags.Parse(args); err != nil {
		return err
	}
	nameValue := strings.TrimSpace(*name)
	if nameValue == "" {
		return fmt.Errorf("请用 --name 指定项目名称")
	}
	baseURL, err := resolveBaseURL(*api)
	if err != nil {
		return err
	}
	client := newClient(baseURL)
	project, err := client.createProject(context.Background(), nameValue, strings.TrimSpace(*description))
	if err != nil {
		return err
	}
	return printSuccess(map[string]any{
		"api":     baseURL,
		"project": project,
	})
}

func runProjectEnsure(args []string) error {
	flags, api, name, description := projectFlags("project ensure")
	if err := flags.Parse(args); err != nil {
		return err
	}
	nameValue := strings.TrimSpace(*name)
	if nameValue == "" {
		return fmt.Errorf("请用 --name 指定项目名称")
	}
	baseURL, err := resolveBaseURL(*api)
	if err != nil {
		return err
	}
	client := newClient(baseURL)
	project, created, err := client.ensureProject(context.Background(), nameValue, strings.TrimSpace(*description))
	if err != nil {
		return err
	}
	return printSuccess(map[string]any{
		"api":     baseURL,
		"project": project,
		"created": created,
	})
}
