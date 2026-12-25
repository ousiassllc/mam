package decision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Endpoints of the hosted System One providers.
const (
	typeSafeURL   = "https://api.typesafe.ai"
	openRouterURL = "https://openrouter.ai/api"
	cloudflareURL = "https://api.cloudflare.com/client/v4"
	maxResponse   = 1 << 20
)

type wireAsset struct {
	Type       string `json:"type"`
	Format     string `json:"format"`
	DataBase64 string `json:"data_base64"`
}

type wireRequest struct {
	Model     string               `json:"model,omitempty"`
	State     json.RawMessage      `json:"state"`
	Questions map[string]Question  `json:"questions"`
	Assets    map[string]wireAsset `json:"assets,omitempty"` // TypeSafe's image form
	Images    []string             `json:"images,omitempty"` // Clef's extension: data URLs placed before the state
}

type wireResponse struct {
	Model   string            `json:"model"`
	Answers map[string]Answer `json:"answers"`
	Usage   struct {
		InputTokens  int      `json:"input_tokens"`
		OutputTokens int      `json:"output_tokens"`
		Cost         *float64 `json:"cost"` // OpenRouter bills in the response
	} `json:"usage"`
}

// isClef reports whether the model takes images in Clef's "images" form.
func isClef(model string) bool { return strings.Contains(strings.ToLower(model), "clef") }

// wireBody is the request body of req for the model: with clef the images go as data URLs (Clef's extension),
// else as assets referred to in the state (TypeSafe's form, which the relay takes too).
func wireBody(model string, clef bool, req Request) (wireRequest, error) {
	body := wireRequest{Model: model, Questions: req.Questions}
	var refs []string
	for i, img := range req.Images {
		format, ok := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp"}[img.MimeType]
		if !ok || (format == "webp" && !clef) {
			return wireRequest{}, fmt.Errorf("decision: the model %s does not take %s images", model, img.MimeType)
		}
		data := base64.StdEncoding.EncodeToString(img.Data)
		if clef {
			body.Images = append(body.Images, "data:"+img.MimeType+";base64,"+data)
			continue
		}
		ref := "mam-image-" + strconv.Itoa(i+1) + "-end"
		refs = append(refs, ref)
		if body.Assets == nil {
			body.Assets = map[string]wireAsset{}
		}
		body.Assets[ref] = wireAsset{Type: "image", Format: format, DataBase64: data}
	}
	var err error
	body.State, err = marshalState(req.State, refs)
	return body, err
}

// call is one System One request to the provider of t.
func (c *Client) call(ctx context.Context, cfg Config, t Target, req Request) (Result, error) {
	url, credentialID, keyNeeded, model := "", "", true, t.Model
	var payload any
	switch t.Provider {
	case ProviderTypeSafe:
		url, credentialID = c.base(typeSafeURL)+"/v1/systemone", ProviderTypeSafe
	case ProviderOpenRouter:
		url, credentialID = c.base(openRouterURL)+"/v1/systemone", ProviderOpenRouter
	case ProviderLocalOne:
		url, keyNeeded = strings.TrimRight(cfg.LocalBaseURL, "/")+"/v1/systemone", false
	case ProviderCloudflare:
		url, credentialID = c.base(cloudflareURL)+"/accounts/"+cfg.CloudflareAccountID+"/ai/run", ProviderCloudflare
		if strings.HasPrefix(t.Model, "@cf/") {
			url += "/" + t.Model
			model = t.Model[strings.LastIndex(t.Model, "/")+1:] // the selector of the model ("clef-2")
		}
	default:
		return Result{}, fmt.Errorf("decision: %q is not a System One provider", t.Provider)
	}
	body, err := wireBody(model, isClef(model) && (t.Provider == ProviderCloudflare || t.Provider == ProviderLocalOne), req)
	if err != nil {
		return Result{}, err
	}
	payload = body
	if t.Provider == ProviderCloudflare && !strings.HasPrefix(t.Model, "@cf/") { // a third-party model of AI Gateway
		body.Model = ""
		payload = struct {
			Model string      `json:"model"`
			Input wireRequest `json:"input"`
		}{t.Model, body}
	}
	header := http.Header{"Content-Type": {"application/json"}}
	if keyNeeded {
		key, err := c.keys.Get(credentialID)
		if err != nil {
			return Result{}, fmt.Errorf("decision: API key of %s: %w", credentialID, err)
		}
		header.Set("Authorization", "Bearer "+key)
	}
	if t.Provider == ProviderTypeSafe && len(body.Assets) > 0 {
		header.Set("TypeSafe-Danger-Zone-Images", "true")
	}
	out, err := c.post(ctx, url, header, payload)
	if err != nil {
		return Result{}, err
	}
	res := Result{
		Answers: out.Answers, Provider: t.Provider, Model: t.Model, InputTokens: out.Usage.InputTokens, OutputTokens: out.Usage.OutputTokens,
		ActualUSD: out.Usage.Cost, CostUSD: float64(out.Usage.InputTokens) * inputPrice(t) / 1e6,
	}
	return res, answered(req, res.Answers)
}

func (c *Client) post(ctx context.Context, url string, header http.Header, payload any) (wireResponse, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return wireResponse{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return wireResponse{}, err
	}
	req.Header = header
	res, err := c.http.Do(req)
	if err != nil {
		return wireResponse{}, fmt.Errorf("decision: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse))
	if err != nil {
		return wireResponse{}, fmt.Errorf("decision: read response: %w", err)
	}
	if res.StatusCode/100 != 2 {
		return wireResponse{}, fmt.Errorf("decision: status %d", res.StatusCode)
	}
	// The Cloudflare REST API wraps the model's output in {"result": ..., "success": true}.
	var out struct {
		wireResponse
		Result *wireResponse `json:"result"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return wireResponse{}, fmt.Errorf("decision: decode response: %w", err)
	}
	if out.Result != nil {
		return *out.Result, nil
	}
	return out.wireResponse, nil
}

// answered checks that every question has a usable answer.
func answered(req Request, answers map[string]Answer) error {
	for id, q := range req.Questions {
		a, ok := answers[id]
		if !ok {
			return errors.New("decision: the response does not answer " + id)
		}
		if q.Type == TypeChoice && !slices.Contains(keysOf(q.Criteria), a.Choice) {
			return fmt.Errorf("decision: the answer to %s is not one of the options", id)
		}
	}
	return nil
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
