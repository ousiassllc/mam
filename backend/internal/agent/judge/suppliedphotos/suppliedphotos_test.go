package suppliedphotos_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/judge"
	"github.com/ousiassllc/mam/backend/internal/agent/judge/suppliedphotos"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestLoad_ALargePhotoIsScaledDown(t *testing.T) {
	var large bytes.Buffer
	require.NoError(t, png.Encode(&large, image.NewRGBA(image.Rect(0, 0, 3000, 1500))))

	got := suppliedphotos.Load([]string{"a"}, func(string) (string, []byte, bool) { return "image/png", large.Bytes(), true })

	require.Len(t, got, 1)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(got[0].Data))
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", got[0].MimeType)
	assert.Equal(t, "jpeg", format)
	assert.Equal(t, image.Pt(1024, 512), image.Pt(cfg.Width, cfg.Height))
}

// In the strict mode the supplied photo is the Product Reference, which the Judge is shown as a reference image.
func TestEvaluate_ALargeReferenceImageIsScaledDown(t *testing.T) {
	var large bytes.Buffer
	require.NoError(t, png.Encode(&large, image.NewRGBA(image.Rect(0, 0, 3000, 1500))))
	model := &refusing{}
	j := judge.New(model, oneFrame{}, nil, judge.DefaultConfig(), slog.New(slog.DiscardHandler))

	_, err := j.Evaluate(context.Background(), judge.Input{References: []judge.RefImage{{Kind: domain.RefProduct, MimeType: "image/png", Data: large.Bytes()}}})

	require.NoError(t, err)
	require.Len(t, model.requests, 1)
	assert.Equal(t, "image/jpeg", model.requests[0].Images[0].MimeType)
}

// refusing is a provider that takes no request with the supplied photo in it.
type refusing struct{ requests []llm.Request }

func (r *refusing) Complete(_ context.Context, _ llm.Agent, req llm.Request) (llm.Response, error) {
	r.requests = append(r.requests, req)
	for _, img := range req.Images {
		if string(img.Data) == "photo" {
			return llm.Response{}, &llm.APIError{Status: http.StatusRequestEntityTooLarge, Message: "too large"}
		}
	}
	return llm.Response{Text: `{"result":"pass","overall_confidence":0.9,"issues":[]}`}, nil
}

type oneFrame struct{}

func (oneFrame) Sample(context.Context, string, judge.SampleSpec) (judge.Clip, error) {
	return judge.Clip{Duration: 1, FPS: 24, Frames: []judge.Frame{{JPEG: []byte("frame")}}}, nil
}

func TestEvaluate_ARefusedRequestIsAskedAgainWithoutTheSuppliedPhotos(t *testing.T) {
	model := &refusing{}
	j := judge.New(model, oneFrame{}, nil, judge.DefaultConfig(), slog.New(slog.DiscardHandler))

	res, err := j.Evaluate(context.Background(), judge.Input{Supplied: []llm.Image{{MimeType: "image/png", Data: []byte("photo")}}})

	require.NoError(t, err)
	assert.Equal(t, domain.JudgePass, res.Result)
	require.Len(t, model.requests, 2)
	assert.NotContains(t, model.requests[1].User, "SUPPLIED PHOTOS")
	assert.Len(t, model.requests[1].Images, 1, "the frame stays")
}
