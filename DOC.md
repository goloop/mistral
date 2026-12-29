# mistral - reference

The full reference for the `mistral` package: the client, the shared `goloop/ai`
model, chat completions (interface and native), streaming, embeddings and
models.

Ukrainian version: **[DOC.UK.md](DOC.UK.md)**.

## Contents

- [Mental model](#mental-model)
- [Creating a client](#creating-a-client)
- [Generate and Stream](#generate-and-stream)
- [Structured output](#structured-output)
- [Hosted web search](#hosted-web-search)
- [Capabilities and model-level refusals](#capabilities-and-model-level-refusals)
- [Native chat completions](#native-chat-completions)
- [Tools, images and system prompts](#tools-images-and-system-prompts)
- [Embeddings](#embeddings)
- [Models](#models)
- [Options and errors](#options-and-errors)

## Mental model

`mistral.Client` implements `ai.Client`, the provider-agnostic contract from
`github.com/goloop/ai`. The shared `Generate` and `Stream` cover the common
ground - chat with tools, images and streaming - so code written against the
interface runs on any provider.

Provider-specific power lives in native methods: the full `ChatCompletion`
request, embeddings and model listing. The wire format is chat-completions
compatible.

```go
import (
	"github.com/goloop/ai"
	"github.com/goloop/mistral"
)
```

## Creating a client

```go
c := mistral.New(os.Getenv("MISTRAL_API_KEY"))

c = mistral.New(apiKey, mistral.WithTimeout(30*time.Second))
```

The base URL defaults to `https://api.mistral.ai/v1`. Point `WithBaseURL` at any
compatible endpoint to reuse this client against another gateway.

## Generate and Stream

```go
resp, err := c.Generate(ctx, &ai.Request{
	Model:    mistral.ModelLargeLatest,
	System:   "You are concise.",
	Messages: []ai.Message{ai.UserText("Name three primary colors.")},
})
resp.Text()
resp.ToolCalls()
resp.Usage
```

`Stream` returns `iter.Seq2[ai.Chunk, error]`: text deltas as chunks with
`Text`, a finished tool call as a chunk with `ToolCall`, and a final chunk with
`Done` and `Usage`.

## Structured output

`ai.Request.Format` maps onto the provider's own `response_format`, so a request for JSON
is enforced by the provider rather than merely asked for:

```go
resp, err := c.Generate(ctx, &ai.Request{
	Model:    "the-model",
	Messages: []ai.Message{ai.UserText("Draft SEO fields for this article.")},
	Format: &ai.Format{
		Type:   ai.FormatJSONSchema,
		Name:   "seo",
		Schema: schema,
	},
})

var seo SEO
err = resp.JSON(&seo)
```

`ai.FormatJSON` goes out as `{"type":"json_object"}` and `ai.FormatJSONSchema`
as `{"type":"json_schema", ...}`. Plain JSON mode also appends
`ai.Format.Instruction()` to the system prompt: this wire format rejects
`json_object` unless the word "json" appears in the messages. Your own system
prompt is kept and the instruction follows it; schema mode leaves it untouched.


`ai.Response.Format` is `ai.FormatNative`: this provider enforces every shape
it accepts. Which models support schema mode is the provider's business - there
is no capability table here, so an unsupported pairing is reported by the
provider itself.

## Native chat completions

For provider-only options build a `ChatRequest` and call `ChatCompletion` or
`ChatCompletionStream`:

```go
resp, err := c.ChatCompletion(ctx, &mistral.ChatRequest{
	Model:          mistral.ModelLargeLatest,
	Messages:       []mistral.ChatMessage{{Role: "user", Content: "as JSON"}},
	ResponseFormat: json.RawMessage(`{"type":"json_object"}`),
})
```

The request carries only parameters this API has. `Seed` is sent as
`random_seed`. The API has no `user` and no `stream_options`, so the `User` and
`StreamOptions` fields are deprecated and never sent; a stream reports its
usage in its last chunk without being asked. While a reasoning model thinks,
the content of a streamed delta arrives as a list of chunks: the text chunks
are joined into `Delta.Content` and `ai.Chunk.Text`, and the thinking is left
out of the answer. A request that fails validation (422) yields an
`ai.APIError` whose message lists each problem with its location.

## Tools, images and system prompts

Tool use, images and system prompts use the shared `ai` types: `ai.Tool`,
`ai.Image`, `ai.ToolResult` and a `RoleSystem` message or the `System` field.
Tool results are sent back as `RoleTool` messages whose `ai.ToolResult.ID`
matches the `ai.ToolUse.ID`. Inline image bytes are sent as a base64 data URI
(use a vision model such as `ModelPixtral`).

## Embeddings

```go
vecs, err := c.Embed(ctx, mistral.ModelEmbed, "hello", "world")
// or the full request:
resp, err := c.Embeddings(ctx, &mistral.EmbeddingRequest{
	Model: mistral.ModelEmbed, Input: []string{"hello"},
})
```

## Models

```go
models, err := c.Models(ctx)
m, err := c.GetModel(ctx, mistral.ModelLargeLatest)
```

## Hosted web search

`ai.Request.Hosted` is answered with `ai.ErrNoHosted` before the request
leaves.

This provider's hosted search belongs to its conversations and agents endpoints,
not to the chat endpoint this package speaks. Its own documentation gives the
reason: a chat reply carries no references, and references are the half that
makes a searched answer checkable.

The refusal is the documented behavior, not a gap left in silence: an answer
produced without the search that was asked for looks exactly like one produced
with it, so failing loudly is the only way you can tell them apart. If you would
rather have the answer anyway, ask again without `Hosted`.

## Capabilities and model-level refusals

This driver implements `ai.Capable` and reports no hosted capability - the
same answer `ai.Request.Hosted` already gets here, now available before the
call instead of only as an error after it. A conformance test pins the two
together.

A refusal the provider reports only as a 400 - "this model cannot produce that
format" - now arrives wrapped in `ai.ErrNoFormat`, so one `errors.Is` replaces
matching English prose in an error message; the provider's own `ai.APIError`
stays reachable with `errors.As`. The wrapping is deliberately narrow: only a
400, only a format the request actually asked for, only an error naming that
exact field.

## Options and errors

Options: `WithBaseURL`, `WithHTTPClient`, `WithTimeout`, `WithMaxRetries`,
`WithHeader`.

A non-success response becomes an `*ai.APIError` with `Status`, `Type`, `Code`,
`Message` and the raw body:

```go
var apiErr *ai.APIError
if errors.As(err, &apiErr) && apiErr.Status == http.StatusTooManyRequests {
	// back off
}
```

Requests missing a model or messages fail before the network with
`ai.ErrNoModel` or `ai.ErrNoMessages`.

## Release v1.1.5

Reject nil native chat and stream requests.

## Request behavior

`Embed` returns one nonempty vector per input, in input order. Partial replies and invalid or duplicate indexes return an error.
