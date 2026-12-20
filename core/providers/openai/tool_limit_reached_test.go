package openai

import (
	"testing"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/tidwall/gjson"
)

// TestResponsesInputKeepsToolLimitReached verifies an OGX tool_limit_reached
// item sent back as input reaches the upstream with its tool and limit.
func TestResponsesInputKeepsToolLimitReached(t *testing.T) {
	input := []byte(`[
		{"role":"user","content":[{"type":"input_text","text":"search"}]},
		{"type":"tool_limit_reached","id":"tlr_1","tool":"web_search","limit":5}
	]`)

	var in OpenAIResponsesRequestInput
	if err := in.UnmarshalJSON(input); err != nil {
		t.Fatalf("unmarshal input: %v", err)
	}
	req := ToOpenAIResponsesRequest(nil, &schemas.BifrostResponsesRequest{
		Provider: schemas.OpenAI,
		Model:    "gpt-4o",
		Input:    in.OpenAIResponsesRequestInputArray,
	})
	if req == nil {
		t.Fatal("ToOpenAIResponsesRequest returned nil")
	}
	out, err := req.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	got := gjson.GetBytes(out, "input.1")
	if got.Get("type").String() != "tool_limit_reached" || got.Get("tool").String() != "web_search" || got.Get("limit").Int() != 5 || got.Get("id").String() != "tlr_1" {
		t.Fatalf("tool_limit_reached item not preserved: %s", got.Raw)
	}
}
