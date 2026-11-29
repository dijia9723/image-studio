// Package translate 提供在线翻译兜底：桌面端 WebView2 不支持系统本地翻译模型时使用。
package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	endpoint = "https://translate.volcengine.com/crx/translate/v1/"
	// maxChunk 是单次请求允许的最大字符数，超出时按行/空格切分后逐段翻译。
	maxChunk = 3500
	// maxInput 是单次接口调用的总字符上限，与前端提示词长度限制保持一致。
	maxInput = 40000
)

var (
	ErrUnavailable = errors.New("translation service unavailable")
	ErrInvalidText = errors.New("invalid translation text")
)

type Service struct {
	client *http.Client
}

func NewService() *Service {
	return &Service{client: &http.Client{Timeout: 60 * time.Second}}
}

type translateRequest struct {
	SourceLanguage string `json:"source_language"`
	TargetLanguage string `json:"target_language"`
	Text           string `json:"text"`
}

type translateResponse struct {
	Translation string `json:"translation"`
	BaseResp    struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_message"`
	} `json:"base_resp"`
}

// Translate 把 text 从 from 翻译成 to（to 仅支持 en / zh）。
func (s *Service) Translate(ctx context.Context, text, from, to string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxInput || (to != "en" && to != "zh") {
		return "", ErrInvalidText
	}

	chunks := split(text)
	parts := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		if strings.TrimSpace(chunk) == "" {
			parts = append(parts, chunk)
			continue
		}
		translated, err := s.translateChunk(ctx, chunk, normalize(from), to)
		if err != nil {
			return "", err
		}
		parts = append(parts, translated)
	}
	return strings.Join(parts, "\n"), nil
}

func (s *Service) translateChunk(ctx context.Context, text, from, to string) (string, error) {
	payload, err := json.Marshal(translateRequest{SourceLanguage: from, TargetLanguage: to, Text: text})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var out translateResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	translated := strings.TrimSpace(out.Translation)
	if out.BaseResp.StatusCode != 0 || translated == "" {
		return "", fmt.Errorf("%w: %s", ErrUnavailable, out.BaseResp.StatusMsg)
	}
	return translated, nil
}

// split 把长文本切成不超过 maxChunk 的片段，优先在换行或空格处断开。
func split(text string) []string {
	runes := []rune(text)
	var chunks []string
	for len(runes) > maxChunk {
		cut := maxChunk
		for i := maxChunk; i > maxChunk/2; i-- {
			if runes[i-1] == '\n' || runes[i-1] == ' ' {
				cut = i
				break
			}
		}
		chunks = append(chunks, string(runes[:cut]))
		runes = runes[cut:]
	}
	if len(runes) > 0 {
		chunks = append(chunks, string(runes))
	}
	return chunks
}

func normalize(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if index := strings.IndexAny(code, "-_"); index > 0 {
		code = code[:index]
	}
	if len(code) == 2 || len(code) == 3 {
		return code
	}
	return "auto"
}
