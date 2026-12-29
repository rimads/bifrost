package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	mcpgo "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maximhq/bifrost/core/schemas"
)

// lineLogger keeps every line logged above debug.
type lineLogger struct {
	MockLogger
	mu    sync.Mutex
	lines []string
}

func (l *lineLogger) add(msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(msg, args...))
}

func (l *lineLogger) Info(msg string, args ...any)  { l.add(msg, args...) }
func (l *lineLogger) Warn(msg string, args ...any)  { l.add(msg, args...) }
func (l *lineLogger) Error(msg string, args ...any) { l.add(msg, args...) }

// statusTracer records the status each span ends with.
type statusTracer struct {
	schemas.NoOpTracer
	statuses map[string]string
}

func (s *statusTracer) StartSpan(ctx context.Context, name string, _ schemas.SpanKind) (context.Context, schemas.SpanHandle) {
	return ctx, name
}

func (s *statusTracer) EndSpan(handle schemas.SpanHandle, status schemas.SpanStatus, msg string) {
	if name, ok := handle.(string); ok {
		s.statuses[name] = fmt.Sprintf("%v %s", status, msg)
	}
}

// TestFailedToolCallKeepsItsTextOffTelemetry: a tool server's error can quote the
// call's arguments (pydantic validation errors do). The caller still gets that text;
// the log line and the span's status, which is exported even with content logging
// off, carry the failure's class only.
func TestFailedToolCallKeepsItsTextOffTelemetry(t *testing.T) {
	const quoted = "input_value='Jane, metformin'"
	s := server.NewMCPServer("test-quoting-tool", "1.0.0", server.WithToolCapabilities(true))
	s.AddTool(mcpgo.NewTool("lookup", mcpgo.WithDescription("Lookup tool")),
		func(context.Context, mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
			return nil, errors.New("1 validation error: " + quoted)
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(s))
	t.Cleanup(ts.Close)

	log := &lineLogger{}
	m := NewMCPManager(context.Background(), schemas.MCPConfig{}, nil, log, nil)
	t.Cleanup(func() { _ = m.Cleanup() })
	config := newRecoveryClientConfig("client-quoting", "quoting", ts.URL)
	require.NoError(t, m.connectToMCPClient(context.Background(), config))

	tracer := &statusTracer{statuses: map[string]string{}}
	ctx := schemas.NewBifrostContext(context.Background(), schemas.NoDeadline)
	ctx.SetValue(schemas.BifrostContextKeyTracer, schemas.Tracer(tracer))
	name := config.Name + "-lookup"
	_, bErr := m.RunWithPluginPipeline(ctx, &schemas.BifrostMCPRequest{
		RequestType: schemas.MCPRequestTypeChatToolCall,
		ClientName:  config.Name,
	}, func(*schemas.BifrostMCPRequest) (*schemas.BifrostMCPResponse, error) {
		_, bErr := m.ExecuteChatTool(ctx, &schemas.ChatAssistantMessageToolCall{
			Function: schemas.ChatAssistantMessageToolCallFunction{Name: &name, Arguments: "{}"},
		})
		require.NotNil(t, bErr)
		return nil, fmt.Errorf("%s: %w", bErr.Error.Message, ErrMCPToolCallFailed)
	})

	require.NotNil(t, bErr)
	assert.Contains(t, bErr.Error.Message, quoted, "the caller still gets the tool's own message")
	require.NotEmpty(t, tracer.statuses)
	for span, status := range tracer.statuses {
		assert.NotContains(t, status, quoted, "status of span %s", span)
	}
	logged := strings.Join(log.lines, "\n")
	assert.Contains(t, logged, "Tool execution failed for")
	assert.NotContains(t, logged, quoted)
}
