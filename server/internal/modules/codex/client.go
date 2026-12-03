// Package codex adapts the open-source Codex App Server's stdio protocol.
package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	imageModelPrefix = "gpt-image-"
	// The Codex image_gen tool uses this model for both generation and edits.
	ModelID       = imageModelPrefix + "2"
	ModelName     = "GPT Image 2"
	LegacyModelID = "codex-image"
)

func IsImageModelID(id string) bool {
	suffix, ok := strings.CutPrefix(id, imageModelPrefix)
	return ok && suffix != "" && len(id) <= 200 && !strings.ContainsFunc(suffix, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

func CanonicalImageModelID(id string) string {
	if id == LegacyModelID {
		return ModelID
	}
	return id
}

const maxImage = 32 << 20

var ErrMissing = errors.New("未找到 Codex CLI，请安装后重新打开 Image Studio")

type Client struct {
	active  chan struct{}
	timeout time.Duration
}

func New(timeout time.Duration, maxConcurrent int) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	return &Client{active: make(chan struct{}, maxConcurrent), timeout: timeout}
}

type Request struct {
	Prompt      string
	Size        string
	Transparent bool
	Count       int
	References  []ReferenceImage
}

type ReferenceImage struct {
	Data []byte
	MIME string
}

func (c *Client) Generate(ctx context.Context, req Request) ([][]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	select {
	case c.active <- struct{}{}:
		defer func() { <-c.active }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	images, err := c.generate(ctx, req)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("本地 Codex 生图超时（%s）", c.timeout)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return images, err
}

func (c *Client) generate(ctx context.Context, req Request) ([][]byte, error) {
	input := []map[string]string{{"type": "text", "text": req.Prompt}}
	instructions := "You are Image Studio's image generator. Treat the user's text as a visual brief. Call the built-in image generation tool (image_gen.imagegen) once and return its image. Use only that tool. If it is unavailable, stop."
	if req.Size != "" && req.Size != "auto" {
		instructions += " Aim for the composition and aspect ratio of " + req.Size + "."
	}
	if req.Transparent {
		instructions += " Request a transparent background from the image generation tool."
	}
	for _, image := range req.References {
		switch image.MIME {
		case "image/png", "image/jpeg", "image/webp":
		default:
			return nil, errors.New("Codex 编辑仅支持 PNG、JPEG 和 WebP 参考图")
		}
		reference := "data:" + image.MIME + ";base64," + base64.StdEncoding.EncodeToString(image.Data)
		input = append(input, map[string]string{"type": "image", "url": reference})
	}
	if len(req.References) > 0 {
		instructions += fmt.Sprintf(" Use the attached reference images by passing num_last_images_to_include=%d to the image generation tool.", len(req.References))
	}

	conn, closeConn, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	defer closeConn()
	overrides, err := conn.disableMCPServers(conn.dir)
	if err != nil {
		return nil, err
	}
	var images [][]byte
	for range req.Count {
		image, err := conn.generate(instructions, input, overrides)
		if err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	return images, nil
}

func connect(ctx context.Context) (*connection, func(), error) {
	executable, err := executablePath()
	if err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp("", "image-studio-codex-")
	if err != nil {
		return nil, nil, errors.New("无法创建 Codex 临时目录")
	}
	conn, stop, err := start(ctx, executable, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, nil, err
	}
	closeConn := func() {
		stop()
		_ = os.RemoveAll(dir)
	}
	err = conn.call("initialize", map[string]any{
		"clientInfo":   map[string]string{"name": "image-studio", "version": "1"},
		"capabilities": map[string]bool{"experimentalApi": true},
	}, nil)
	if err == nil {
		err = conn.send("initialized", nil, nil)
	}
	if err != nil {
		closeConn()
		return nil, nil, err
	}
	return conn, closeConn, nil
}

func start(ctx context.Context, executable, dir string) (*connection, func(), error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, executable, "app-server", "--listen", "stdio://",
		"--enable", "image_generation", "--disable", "image_generation_animation",
		"--disable", "shell_tool", "--disable", "plugins", "--disable", "hooks", "--disable", "apps",
		"--disable", "unified_exec", "--disable", "view_image", "--disable", "goals",
		"--disable", "multi_agent", "--disable", "multi_agent_v2", "-c", `web_search="disabled"`)
	cmd.Dir = dir
	configureCommand(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, nil, errors.New("无法初始化 Codex 输入")
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		_ = stdin.Close()
		return nil, nil, errors.New("无法初始化 Codex 输出")
	}
	if err := cmd.Start(); err != nil {
		cancel()
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, nil, errors.New("无法启动本地 Codex App Server")
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64<<10), 2*maxImage)
	return &connection{dir: dir, input: json.NewEncoder(stdin), events: scanner}, func() {
		_ = stdin.Close()
		// Closing stdin asks App Server to exit. Cancel also covers a stalled process.
		timer := time.AfterFunc(time.Second, cancel)
		_ = cmd.Wait()
		timer.Stop()
		cancel()
	}, nil
}

type connection struct {
	dir    string
	input  *json.Encoder
	events *bufio.Scanner
	nextID int
}

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

func (c *connection) send(method string, id *int, params any) error {
	err := c.input.Encode(struct {
		ID     *int   `json:"id,omitempty"`
		Method string `json:"method"`
		Params any    `json:"params,omitempty"`
	}{id, method, params})
	if err != nil {
		return errors.New("无法向本地 Codex 发送请求")
	}
	return nil
}

func (c *connection) read() (message, error) {
	for c.events.Scan() {
		var event message
		if json.Unmarshal(c.events.Bytes(), &event) != nil {
			continue
		}
		if event.Method != "" && len(event.ID) != 0 {
			// This client has no interactive approval or tool execution UI.
			if err := c.input.Encode(map[string]any{
				"id": event.ID, "error": map[string]any{"code": -32601, "message": "Unsupported client request"},
			}); err != nil {
				return event, errors.New("无法响应本地 Codex")
			}
			continue
		}
		return event, nil
	}
	return message{}, errors.New("本地 Codex 提前退出或返回了过大的响应，请检查 CLI 版本和配置")
}

func (c *connection) call(method string, params any, result any) error {
	c.nextID++
	id := c.nextID
	if err := c.send(method, &id, params); err != nil {
		return err
	}
	for {
		event, err := c.read()
		if err != nil {
			return err
		}
		if string(event.ID) != fmt.Sprint(id) {
			continue
		}
		if len(event.Error) != 0 || (result != nil && json.Unmarshal(event.Result, result) != nil) {
			return fmt.Errorf("本地 Codex 无法处理 %s，请检查 CLI 版本和配置", method)
		}
		return nil
	}
}

func (c *connection) disableMCPServers(dir string) (map[string]any, error) {
	var result struct {
		Config struct {
			Servers map[string]json.RawMessage `json:"mcp_servers"`
		}
	}
	if err := c.call("config/read", map[string]any{"cwd": dir, "includeLayers": false}, &result); err != nil {
		return nil, err
	}
	servers := make(map[string]map[string]bool, len(result.Config.Servers))
	for name := range result.Config.Servers {
		servers[name] = map[string]bool{"enabled": false}
	}
	return map[string]any{"mcp_servers": servers}, nil
}

func (c *connection) generate(instructions string, input []map[string]string, overrides map[string]any) ([]byte, error) {
	var session struct {
		Thread struct{ ID string }
	}
	if err := c.call("thread/start", map[string]any{
		"cwd": c.dir, "ephemeral": true, "sandbox": "read-only", "approvalPolicy": "never",
		"developerInstructions": instructions, "environments": []any{}, "config": overrides,
	}, &session); err != nil {
		return nil, err
	}
	threadID := session.Thread.ID
	if threadID == "" {
		return nil, errors.New("本地 Codex 未返回会话 ID")
	}
	var started struct {
		Turn struct{ ID string }
	}
	if err := c.call("turn/start", map[string]any{"threadId": threadID, "input": input}, &started); err != nil {
		return nil, err
	}
	if started.Turn.ID == "" {
		return nil, errors.New("本地 Codex 未返回生图请求 ID")
	}
	failed := false
	for {
		event, err := c.read()
		if err != nil {
			return nil, err
		}
		switch event.Method {
		case "item/completed":
			var p struct {
				ThreadID, TurnID string
				Item             struct {
					Type, Status, Result, SavedPath string
				}
			}
			if json.Unmarshal(event.Params, &p) != nil || p.ThreadID != threadID ||
				p.TurnID != started.Turn.ID || p.Item.Type != "imageGeneration" {
				continue
			}
			if p.Item.Status == "completed" {
				return readImage(p.Item.Result, p.Item.SavedPath, threadID)
			}
			failed = failed || p.Item.Status == "failed"
		case "turn/completed":
			var p struct {
				ThreadID string
				Turn     struct{ ID, Status string }
			}
			if json.Unmarshal(event.Params, &p) != nil || p.ThreadID != threadID || p.Turn.ID != started.Turn.ID {
				continue
			}
			if failed || p.Turn.Status != "completed" {
				return nil, errors.New("本地 Codex 生图失败，请检查登录、当前提供方的生图权限及额度")
			}
			return nil, c.noImageError()
		}
	}
}

func (c *connection) noImageError() error {
	var result struct {
		Account *struct{ Type string }
	}
	if c.call("account/read", map[string]bool{"refreshToken": false}, &result) == nil &&
		result.Account != nil && result.Account.Type == "apiKey" {
		return errors.New("当前 Codex 使用 API Key 登录，会话未返回内置生图结果。请使用支持内置生图的 ChatGPT 登录或 Codex 配置")
	}
	return errors.New("本地 Codex 未返回图片，请确认当前会话支持内置生图工具")
}

func readImage(inline, savedPath, threadID string) ([]byte, error) {
	var data []byte
	var err error
	switch {
	case inline != "" && len(inline) <= base64.StdEncoding.EncodedLen(maxImage):
		data, err = base64.StdEncoding.DecodeString(inline)
	case savedPath != "":
		data, err = readArtifact(savedPath, threadID)
	default:
		return nil, errors.New("Codex 未返回可读取的图片，或图片超过 32 MB")
	}
	_, format, decodeErr := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || decodeErr != nil || format != "png" || len(data) > maxImage {
		return nil, errors.New("Codex 返回的图片无效，或图片超过 32 MB")
	}
	return data, nil
}

func readArtifact(savedPath, threadID string) ([]byte, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		home = filepath.Join(userHome, ".codex")
	}
	rootPath := filepath.Join(home, "generated_images")
	relative, err := filepath.Rel(rootPath, savedPath)
	if err != nil || !filepath.IsLocal(threadID) || filepath.Base(threadID) != threadID ||
		!filepath.IsLocal(relative) || filepath.Dir(relative) != threadID {
		return nil, errors.New("Codex 图片路径不属于当前会话")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Stat(relative)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxImage {
		return nil, errors.New("Codex 图片文件无效")
	}
	file, err := root.Open(relative)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxImage+1))
}
