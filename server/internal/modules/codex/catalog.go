package codex

import (
	"context"
	"errors"
	"strings"
	"time"
)

type ImageModel struct {
	ID   string
	Name string
}

func ListImageModels(ctx context.Context) ([]ImageModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, closeConn, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	defer closeConn()
	return conn.listImageModels()
}

func (c *connection) listImageModels() ([]ImageModel, error) {
	// Image generation is a built-in tool and may not appear in the session model catalog.
	models := []ImageModel{{ID: ModelID, Name: ModelName}}
	seen := map[string]bool{ModelID: true}
	cursors := map[string]bool{}
	params := map[string]any{"limit": 100}
	for {
		var page struct {
			Data []struct {
				Model       string
				DisplayName string
				Hidden      bool
			}
			NextCursor string
		}
		if err := c.call("model/list", params, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Data {
			if item.Hidden || seen[item.Model] || !IsImageModelID(item.Model) {
				continue
			}
			name := strings.TrimSpace(item.DisplayName)
			if name == "" {
				name = item.Model
			}
			models = append(models, ImageModel{ID: item.Model, Name: name})
			seen[item.Model] = true
		}
		if page.NextCursor == "" {
			return models, nil
		}
		if cursors[page.NextCursor] {
			return nil, errors.New("Codex 返回的模型列表分页无效")
		}
		cursors[page.NextCursor] = true
		params["cursor"] = page.NextCursor
	}
}
