package llm

import (
	"context"
	"fmt"
)

// CompleteTarget calls one target directly, with the retries and the circuit breaker of its provider but no
// alternative: for callers that hold their own assignment (the decision models). agent only names the call in logs.
func (c *Client) CompleteTarget(ctx context.Context, agent Agent, t Target, req Request) (Response, error) {
	if req.MaxTokens <= 0 {
		req.MaxTokens = DefaultMaxTokens
	}
	done, err := c.callTarget(ctx, agent, t, req)
	if err != nil {
		return Response{}, fmt.Errorf("%s/%s: %w", t.Provider, t.Model, err)
	}
	return Response{Text: done.Text, Provider: t.Provider, Model: t.Model, Usage: done.Usage}, nil
}
