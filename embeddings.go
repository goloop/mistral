package mistral

import (
	"context"
	"fmt"

	"github.com/goloop/ai"
)

// EmbeddingRequest is the native embeddings request.
type EmbeddingRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

// Embedding is one embedding vector with its position in the input.
type Embedding struct {
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

// EmbeddingResponse is the native embeddings response.
type EmbeddingResponse struct {
	Model string      `json:"model"`
	Data  []Embedding `json:"data"`
	Usage ChatUsage   `json:"usage"`
}

// Embeddings sends a native embeddings request.
func (c *Client) Embeddings(
	ctx context.Context,
	req *EmbeddingRequest,
) (*EmbeddingResponse, error) {
	if req == nil {
		return nil, ai.ErrNoRequest
	}
	var out EmbeddingResponse
	if err := c.postJSON(ctx, "/embeddings", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Embed embeds one or more inputs and returns one vector per input in order.
// A partial response or an invalid or duplicate index is an error.
func (c *Client) Embed(
	ctx context.Context,
	model string,
	input ...string,
) ([][]float64, error) {
	resp, err := c.Embeddings(ctx, &EmbeddingRequest{Model: model, Input: input})
	if err != nil {
		return nil, err
	}
	if len(resp.Data) != len(input) {
		return nil, fmt.Errorf("mistral: expected %d embeddings, got %d", len(input), len(resp.Data))
	}
	vecs := make([][]float64, len(input))
	for _, e := range resp.Data {
		if e.Index < 0 || e.Index >= len(vecs) || vecs[e.Index] != nil || len(e.Embedding) == 0 {
			return nil, fmt.Errorf("mistral: invalid embedding at index %d", e.Index)
		}
		vecs[e.Index] = e.Embedding
	}
	return vecs, nil
}
