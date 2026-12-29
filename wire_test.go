package mistral

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/goloop/ai"
)

// The request carries only parameters this API has: the seed under its own
// name, and neither stream_options nor user.
func TestRequestUsesTheParametersOfThisAPI(t *testing.T) {
	var bodies []map[string]json.RawMessage
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]json.RawMessage
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		bodies = append(bodies, body)
		if string(body["stream"]) == "true" {
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":1}}\n\ndata: [DONE]\n\n")
			return
		}
		io.WriteString(w, `{"model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	})
	defer done()

	seed := 7
	native := &ChatRequest{
		Model: "m", Messages: []ChatMessage{{Role: "user", Content: "hi"}},
		Seed: &seed, User: "someone", StreamOptions: &streamOptions{IncludeUsage: true},
	}
	if _, err := c.ChatCompletion(context.Background(), native); err != nil {
		t.Fatal(err)
	}
	for _, err := range c.ChatCompletionStream(context.Background(), native) {
		if err != nil {
			t.Fatal(err)
		}
	}
	var usage *ai.Usage
	for chunk, err := range c.Stream(context.Background(), &ai.Request{Model: "m", Messages: []ai.Message{ai.UserText("hi")}}) {
		if err != nil {
			t.Fatal(err)
		}
		if chunk.Done {
			usage = chunk.Usage
		}
	}
	if usage == nil || usage.InputTokens != 3 || usage.OutputTokens != 1 {
		t.Fatalf("usage of the stream: %+v", usage)
	}

	if len(bodies) != 3 {
		t.Fatalf("%d requests", len(bodies))
	}
	for i, body := range bodies {
		for _, absent := range []string{"stream_options", "user", "seed"} {
			if _, ok := body[absent]; ok {
				t.Errorf("request %d carries %q", i, absent)
			}
		}
	}
	if got := string(bodies[0]["random_seed"]); got != "7" {
		t.Errorf("random_seed = %q", got)
	}
}

// While a reasoning model thinks, the content of a delta is a list of chunks.
// The thinking is not part of the answer; the text chunks are.
func TestStreamReadsListContent(t *testing.T) {
	events := []string{
		`data: {"choices":[{"index":0,"delta":{"role":"assistant","content":[{"type":"thinking","thinking":[{"type":"text","text":"let me see"}]}]}}]}`, "",
		`data: {"choices":[{"index":0,"delta":{"content":[{"type":"text","text":"Hel"},{"type":"text","text":"lo"}]}}]}`, "",
		`data: {"choices":[{"index":0,"delta":{"content":", world"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":5}}`, "",
		`data: [DONE]`, "",
	}
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, strings.Join(events, "\n"))
	})
	defer done()

	var text string
	finished := false
	for chunk, err := range c.Stream(context.Background(), &ai.Request{Model: "m", Messages: []ai.Message{ai.UserText("hi")}}) {
		if err != nil {
			t.Fatal(err)
		}
		text += chunk.Text
		finished = finished || chunk.Done
	}
	if text != "Hello, world" || !finished {
		t.Fatalf("text %q, finished %v", text, finished)
	}

	var native []string
	for chunk, err := range c.ChatCompletionStream(context.Background(), &ChatRequest{Model: "m", Messages: []ChatMessage{{Role: "user", Content: "hi"}}}) {
		if err != nil {
			t.Fatal(err)
		}
		native = append(native, chunk.Choices[0].Delta.Content)
	}
	if got := strings.Join(native, "|"); got != "|Hello|, world" {
		t.Fatalf("native contents %q", got)
	}

	// A value of the wrong kind anywhere else is still an error.
	var chunk ChatStreamChunk
	if err := json.Unmarshal([]byte(`{"choices":[{"delta":{"content":"x","tool_calls":[{"index":[1]}]}}]}`), &chunk); err == nil {
		t.Fatal("a list in the place of a number was accepted")
	}
	if err := json.Unmarshal([]byte(`{"choices":[{"delta":{"content":{"text":"x"}}}]}`), &chunk); err == nil {
		t.Fatal("an object in the place of the content was accepted")
	}
	// A list in a content does not excuse a wrong value beside it, before
	// or after.
	for _, bad := range []string{
		`{"choices":[{"delta":{"content":[{"type":"text","text":"hi"}]},"index":"bad"}]}`,
		`{"id":[],"choices":[{"delta":{"content":[{"type":"text","text":"hi"}]}}]}`,
		`{"choices":[{"index":[0],"delta":{"content":[{"type":"text","text":"hi"}]}}]}`,
		`{"choices":[{"delta":{"content":[{"type":"text","text":"hi"}]}},{"delta":{"content":{"a":1}}}]}`,
	} {
		if err := json.Unmarshal([]byte(bad), &chunk); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	good := `{"id":"e","model":"m","choices":[{"index":1,"delta":{"content":[{"type":"thinking","thinking":[]},{"type":"text","text":"hi"}],` +
		`"tool_calls":[{"index":2,"id":"c","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"stop"},{"delta":{"content":null}}],"usage":{"prompt_tokens":3}}`
	if err := json.Unmarshal([]byte(good), &chunk); err != nil {
		t.Fatal(err)
	}
	first := chunk.Choices[0]
	if chunk.ID != "e" || chunk.Model != "m" || len(chunk.Choices) != 2 || first.Index != 1 || first.Delta.Content != "hi" ||
		first.FinishReason != "stop" || len(first.Delta.ToolCalls) != 1 || first.Delta.ToolCalls[0].Function.Name != "f" ||
		chunk.Usage == nil || chunk.Usage.PromptTokens != 3 {
		t.Fatalf("chunk = %+v", chunk)
	}
}

// A request that fails validation says what was wrong and where.
func TestValidationErrorKeepsItsText(t *testing.T) {
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		io.WriteString(w, `{"object":"error","message":{"detail":[{"type":"extra_forbidden","loc":["body","seed"],"msg":"Extra inputs are not permitted","input":1},{"type":"missing","loc":["body","messages",0,"role"],"msg":"Field required"}]},"type":"invalid_request_error","param":null,"code":null}`)
	})
	defer done()

	_, err := c.Generate(context.Background(), &ai.Request{Model: "m", Messages: []ai.Message{ai.UserText("hi")}})
	var apiErr *ai.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error %v", err)
	}
	const want = "body.seed: Extra inputs are not permitted; body.messages.0.role: Field required"
	if apiErr.Status != 422 || apiErr.Message != want || apiErr.Type != "invalid_request_error" {
		t.Fatalf("status %d, type %q, message %q", apiErr.Status, apiErr.Type, apiErr.Message)
	}
	for body, want := range map[string]string{
		`{"message":"plain","type":"t"}`: "plain",
		`{"message":{"other":1}}`:        `{"other":1}`,
		`{"error":{"message":"nested"}}`: "nested",
		`not json`:                       "",
		`{"message":null,"code":3}`:      "",
	} {
		var got *ai.APIError
		if errors.As(parseError(400, []byte(body)), &got); got.Message != want {
			t.Errorf("%s -> %q, want %q", body, got.Message, want)
		}
	}
}
