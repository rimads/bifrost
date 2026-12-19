package mcp

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type attrRecordingTracer struct {
	schemas.NoOpTracer
	mu    sync.Mutex
	attrs map[string]any
}

func (r *attrRecordingTracer) StartSpan(ctx context.Context, _ string, _ schemas.SpanKind) (context.Context, schemas.SpanHandle) {
	return ctx, struct{}{}
}

func (r *attrRecordingTracer) SetAttribute(_ schemas.SpanHandle, key string, value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.attrs == nil {
		r.attrs = map[string]any{}
	}
	r.attrs[key] = value
}

func runToolCall(t *testing.T, args, result string) map[string]any {
	t.Helper()
	tracer := &attrRecordingTracer{}
	ctx := schemas.NewBifrostContext(context.Background(), schemas.NoDeadline)
	ctx.SetValue(schemas.BifrostContextKeyTracer, tracer)
	name, id := "calc", "call_1"
	req := &schemas.BifrostMCPRequest{
		RequestType: schemas.MCPRequestTypeChatToolCall,
		ChatAssistantMessageToolCall: &schemas.ChatAssistantMessageToolCall{
			ID:       &id,
			Function: schemas.ChatAssistantMessageToolCallFunction{Name: &name, Arguments: args},
		},
	}
	m := &MCPManager{}
	_, bErr := m.RunWithPluginPipeline(ctx, req, func(*schemas.BifrostMCPRequest) (*schemas.BifrostMCPResponse, error) {
		content := result
		return &schemas.BifrostMCPResponse{ChatMessage: &schemas.ChatMessage{
			Role:    schemas.ChatMessageRoleTool,
			Content: &schemas.ChatMessageContent{ContentStr: &content},
		}}, nil
	})
	require.Nil(t, bErr)
	return tracer.attrs
}

func TestToolSpanContentUncappedByDefault(t *testing.T) {
	big := strings.Repeat("r", 100*1024)
	attrs := runToolCall(t, `{"x":1}`, big)

	assert.Equal(t, "calc", attrs[schemas.AttrToolName])
	assert.Equal(t, "call_1", attrs[schemas.AttrToolCallID])
	assert.Equal(t, `{"x":1}`, attrs[schemas.AttrToolCallArguments])
	assert.Contains(t, attrs[schemas.AttrToolCallResult], big)
	assert.NotContains(t, attrs, schemas.AttrToolCallResultTruncated)
}

// setToolContent is tested with an explicit cap: core's switch is set-once per process.
func TestSetToolContentCuts(t *testing.T) {
	big := strings.Repeat("r", 100*1024)
	tracer := &attrRecordingTracer{}
	setToolContent(tracer, struct{}{}, 8192, schemas.AttrToolCallResult, schemas.AttrToolCallResultTruncated, schemas.AttrToolCallResultBytes, big)
	setToolContent(tracer, struct{}{}, 8192, schemas.AttrToolCallArguments, schemas.AttrToolCallArgumentsTruncated, schemas.AttrToolCallArgumentsBytes, `{"x":1}`)

	assert.Len(t, tracer.attrs[schemas.AttrToolCallResult], 8192)
	assert.Equal(t, true, tracer.attrs[schemas.AttrToolCallResultTruncated])
	assert.Equal(t, 100*1024, tracer.attrs[schemas.AttrToolCallResultBytes])
	assert.Equal(t, `{"x":1}`, tracer.attrs[schemas.AttrToolCallArguments])
	assert.NotContains(t, tracer.attrs, schemas.AttrToolCallArgumentsTruncated)
}
