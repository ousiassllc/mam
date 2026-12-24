package artdirector_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
)

// textOnly is a model that refuses a request with images.
type textOnly struct{ requests []llm.Request }

func (m *textOnly) Complete(_ context.Context, _ llm.Agent, req llm.Request) (llm.Response, error) {
	m.requests = append(m.requests, req)
	if len(req.Images) > 0 {
		return llm.Response{}, &llm.APIError{Status: http.StatusBadRequest, Message: "image input is not supported"}
	}
	return llm.Response{Text: `{"references":[{"kind":"keyframe","prompt":"The first frame"}]}`, Model: "fake"}, nil
}

func TestDesign_ShowsTheSuppliedPhotosAndAsksAgainWithoutThemWhenTheModelRefuses(t *testing.T) {
	m := &textOnly{}
	photos := []llm.Image{{MimeType: "image/png", Data: []byte("front"), Caption: "Supplied photo 1"}}

	_, err := artdirector.New(m).Design(context.Background(), artdirector.Input{Photos: photos})

	require.NoError(t, err)
	require.Len(t, m.requests, 2)
	assert.Equal(t, photos, m.requests[0].Images)
	assert.Contains(t, m.requests[0].System, "used unchanged as the product reference")
	assert.Empty(t, m.requests[1].Images)
	assert.Contains(t, m.requests[1].User, "cannot be shown to you")
}

func TestDesign_WithoutSuppliedPhotosSaysNothingAboutThem(t *testing.T) {
	m := &textOnly{}

	_, err := artdirector.New(m).Design(context.Background(), artdirector.Input{})

	require.NoError(t, err)
	assert.NotContains(t, m.requests[0].System, "Supplied photo")
	assert.NotContains(t, m.requests[0].User, "Uploaded images")
}
