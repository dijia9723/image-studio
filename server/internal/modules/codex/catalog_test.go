package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestListImageModels(t *testing.T) {
	var requests bytes.Buffer
	conn := connection{
		input: json.NewEncoder(&requests),
		events: bufio.NewScanner(strings.NewReader(
			`{"id":1,"result":{"data":[{"model":"gpt-6.2-sol"},{"model":"gpt-image-2"},{"model":"gpt-image-2.6-flare","displayName":"Flare"},{"model":"gpt-image-hidden","hidden":true}],"nextCursor":"second"}}` + "\n" +
				`{"id":2,"result":{"data":[{"model":"gpt-image-2.6-flare"},{"model":"gpt-image-2.6-sunburst"},{"model":"gpt-image-"}]}}` + "\n")),
	}
	models, err := conn.listImageModels()
	want := []ImageModel{
		{ID: ModelID, Name: ModelName},
		{ID: "gpt-image-2.6-flare", Name: "Flare"},
		{ID: "gpt-image-2.6-sunburst", Name: "gpt-image-2.6-sunburst"},
	}
	if err != nil || !slices.Equal(models, want) {
		t.Fatalf("filtered catalog: %+v, %v", models, err)
	}
	if !strings.Contains(requests.String(), `"cursor":"second"`) {
		t.Fatalf("missing pagination cursor in %s", &requests)
	}
}
