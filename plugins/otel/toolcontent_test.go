package otel

import (
	"testing"

	"github.com/maximhq/bifrost/core/schemas"
)

// TestToolContentCapture checks the switch exempts only tool arguments and results from the
// profile's disable_content_logging, and never from a virtual key's mark. It swaps the
// process-wide toolContentCaptureOn, so no t.Parallel().
func TestToolContentCapture(t *testing.T) {
	orig := toolContentCaptureOn
	t.Cleanup(func() { toolContentCaptureOn = orig })
	p := &OtelPlugin{pluginSpanFilter: &PluginSpanFilter{}}

	makeTrace := func(keyDisabled bool) *schemas.Trace {
		root := makeSpan("aaaa", "", "request", schemas.SpanKindInternal)
		root.Attributes = map[string]any{schemas.AttrRequestModel: "olive"}
		if keyDisabled {
			root.Attributes[schemas.AttrBifrostContentLoggingDisabled] = true
		}
		tool := makeSpan("bbbb", "aaaa", "mcp.chat_tool_call.calc", schemas.SpanKindMCPTool)
		tool.Attributes = map[string]any{
			schemas.AttrToolName:          "evaluate",
			schemas.AttrToolCallArguments: `{"expr":"1+1"}`,
			schemas.AttrToolCallResult:    `{"value":2}`,
			schemas.AttrInputMessages:     "prompt",
		}
		return &schemas.Trace{TraceID: "00000000000000000000000000000007", RootSpan: root, Spans: []*schemas.Span{root, tool}}
	}
	exported := func(keyDisabled bool) map[string]bool {
		rs := p.convertTraceToResourceSpan("svc", makeTrace(keyDisabled), nil, true, false, false, true)
		got := map[string]bool{}
		for _, s := range rs.ScopeSpans[0].Spans {
			for _, kv := range s.Attributes {
				got[kv.Key] = true
			}
		}
		return got
	}

	toolContentCaptureOn = func() bool { return false }
	if got := exported(false); got[schemas.AttrToolCallArguments] || got[schemas.AttrToolCallResult] || !got[schemas.AttrToolName] {
		t.Errorf("switch off: exported %v; want tool name only", got)
	}

	toolContentCaptureOn = func() bool { return true }
	got := exported(false)
	if !got[schemas.AttrToolCallArguments] || !got[schemas.AttrToolCallResult] {
		t.Errorf("switch on: tool arguments or result missing from %v", got)
	}
	if got[schemas.AttrInputMessages] {
		t.Error("switch on: other content was exported")
	}

	if got := exported(true); got[schemas.AttrToolCallArguments] || got[schemas.AttrToolCallResult] || got[schemas.AttrInputMessages] {
		t.Errorf("switch on, virtual key disabled content: exported %v", got)
	}
}
