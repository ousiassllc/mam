package decision

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
)

// VLM calls one model of the LLM providers. *llm.Client implements it.
type VLM interface {
	CompleteTarget(ctx context.Context, agent llm.Agent, t llm.Target, req llm.Request) (llm.Response, error)
}

func isLLM(provider string) bool { return slices.Contains(llm.Providers(), llm.Provider(provider)) }

const vlmSystem = `You answer typed questions about the attached images and the given context. The images are attached in order.
Return ONLY one JSON object: {"answers": {"<question id>": ANSWER}}.
For a question of type "choice", ANSWER is {"choice": "<one key of its criteria>", "confidence": 0..1}.
For a question of type "noul" (yes / no), ANSWER is {"noul": probability of yes, 0..1}.
Answer every question.`

// target makes one target of the LLM adapter an llm.Completer.
type target struct {
	vlm VLM
	t   llm.Target
}

func (c target) Complete(ctx context.Context, agent llm.Agent, req llm.Request) (llm.Response, error) {
	return c.vlm.CompleteTarget(ctx, agent, c.t, req)
}

// askVLM puts the questions to an existing (multimodal) LLM as one JSON answer.
func (c *Client) askVLM(ctx context.Context, t Target, req Request) (Result, error) {
	if c.vlm == nil {
		return Result{}, errors.New("decision: no LLM adapter")
	}
	user, err := json.Marshal(struct {
		Context   any                 `json:"context,omitempty"`
		Questions map[string]Question `json:"questions"`
	}{req.State, req.Questions})
	if err != nil {
		return Result{}, err
	}
	r := llm.Request{System: vlmSystem, User: string(user)}
	for _, img := range req.Images {
		r.Images = append(r.Images, llm.Image{MimeType: img.MimeType, Data: img.Data})
	}
	to := llm.Target{Provider: llm.Provider(t.Provider), Model: t.Model}
	out, res, err := llm.CompleteJSONResponse[struct {
		Answers map[string]Answer `json:"answers"`
	}](ctx, target{c.vlm, to}, llm.AgentVideoJudge, r)
	result := Result{Answers: out.Answers, Provider: t.Provider, Model: t.Model}
	if u := res.Usage; u != nil {
		result.InputTokens, result.OutputTokens = u.InputTokens, u.OutputTokens
		if price, ok := llm.PriceOf(to); ok {
			result.CostUSD = price.Cost(*u)
		}
	}
	if err != nil {
		return result, err
	}
	return result, answered(req, out.Answers)
}
