package openai

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/maximhq/bifrost/core/schemas"
)

type warnLogger struct {
	testNoopLogger
	mu    sync.Mutex
	lines []string
}

func (l *warnLogger) Warn(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// TestCutStreamEventKeepsItsTextOutOfTheLog: a stream that stops inside an event
// leaves half a JSON object, which the parser's error quotes in full. The log line
// must say that it happened without the model output in it.
func TestCutStreamEventKeepsItsTextOutOfTheLog(t *testing.T) {
	const output = "metformin 500 mg twice daily"
	provider := func(url string, log schemas.Logger) *OpenAIProvider {
		return NewOpenAIProvider(&schemas.ProviderConfig{NetworkConfig: schemas.NetworkConfig{BaseURL: url}}, log)
	}
	tests := map[string]struct {
		event string
		start func(*OpenAIProvider) (chan *schemas.BifrostStreamChunk, *schemas.BifrostError)
	}{
		"chat": {
			event: `data: {"choices":[{"delta":{"content":"` + output,
			start: func(p *OpenAIProvider) (chan *schemas.BifrostStreamChunk, *schemas.BifrostError) {
				return p.ChatCompletionStream(newStreamTestContext(), passthroughPostHook, nil, testKey(), basicChatRequest())
			},
		},
		"text": {
			event: `data: {"choices":[{"text":"` + output,
			start: func(p *OpenAIProvider) (chan *schemas.BifrostStreamChunk, *schemas.BifrostError) {
				return p.TextCompletionStream(newStreamTestContext(), passthroughPostHook, nil, testKey(), &schemas.BifrostTextCompletionRequest{
					Provider: schemas.OpenAI, Model: "repro-model",
					Input: &schemas.TextCompletionInput{PromptStr: schemas.Ptr("hi")},
				})
			},
		},
		"responses": {
			// An object delta takes the second parse, whose error quotes what follows it.
			event: `data: {"type":"response.shell_call_output_content.delta","delta":{"stdout":""},"note":"` + output,
			start: func(p *OpenAIProvider) (chan *schemas.BifrostStreamChunk, *schemas.BifrostError) {
				return p.ResponsesStream(newStreamTestContext(), passthroughPostHook, nil, testKey(), &schemas.BifrostResponsesRequest{
					Provider: schemas.OpenAI, Model: "repro-model",
					Input: []schemas.ResponsesMessage{{
						Role:    schemas.Ptr(schemas.ResponsesInputMessageRoleUser),
						Content: &schemas.ResponsesMessageContent{ContentStr: schemas.Ptr("hi")},
					}},
				})
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			server := completeSSEServer(t, tt.event)
			defer server.Close()
			log := &warnLogger{}
			stream, err := tt.start(provider(server.URL, log))
			if err != nil {
				t.Fatalf("stream setup failed: %v", err)
			}
			collectChunks(t, stream)

			logged := strings.Join(log.lines, "\n")
			if !strings.Contains(logged, "Failed to parse stream response") {
				t.Fatalf("the cut event was not logged, so nothing is tested: %q", logged)
			}
			if strings.Contains(logged, "metformin") {
				t.Errorf("the log quotes model output: %q", logged)
			}
		})
	}
}
