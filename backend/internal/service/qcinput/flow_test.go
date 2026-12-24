package qcinput_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit/mcptest"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/editortest"
	"github.com/ousiassllc/mam/backend/internal/service"
)

// The required texts of the Brief are laid over the Rough Cut and Final QC finds them there, or says they are gone.
func TestRequiredTexts_FromTheBriefToFinalQC(t *testing.T) {
	f := editortest.New(t, func(*mcptest.Env, *mcpkit.Registrar) {})
	f.WithScript()
	ctx := context.Background()
	_, err := f.Services.Projects.UpdateBrief(ctx, f.ProjectID, service.BriefForm{RequiredTexts: "値段: 1円"})
	var invalid *service.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "required_texts", invalid.Field)
	_, err = f.Services.Projects.UpdateBrief(ctx, f.ProjectID, service.BriefForm{RequiredTexts: "PR表記: PR\n価格: 1,980円"})
	require.NoError(t, err)

	view, err := f.Services.Editor.RoughCut(ctx, f.ProjectID, "")
	require.NoError(t, err)
	texts := view.Timeline.Clips[0].Texts
	require.Len(t, texts, 2)
	assert.Equal(t, textel.PositionTop, texts[0].Position)
	assert.Equal(t, "1,980円", texts[1].Text)

	// A price added to the Brief after the cut was made is reported by Final QC.
	_, err = f.Services.Projects.UpdateBrief(ctx, f.ProjectID, service.BriefForm{RequiredTexts: "PR表記: PR\n価格: 1,980円\nCTA: 今すぐ購入"})
	require.NoError(t, err)
	_, err = f.Services.Editor.JudgeTimeline(ctx, view.Timeline.ID)
	require.NoError(t, err)
	_, err = f.Services.Editor.GenerateAudio(ctx, f.ProjectID, "")
	require.NoError(t, err)

	_, err = f.Services.Editor.FinalQC(ctx, f.ProjectID, "")

	require.NoError(t, err)
	assert.Equal(t, string(domain.StateEditing), f.State())
	var findings string
	require.NoError(t, f.DB.Reader().QueryRow(`SELECT content FROM chat_message WHERE project_id = ? AND content LIKE 'Final QC: FAIL%'`, f.ProjectID).Scan(&findings))
	assert.Contains(t, findings, "今すぐ購入")
	assert.NotContains(t, findings, "1,980円")
}
