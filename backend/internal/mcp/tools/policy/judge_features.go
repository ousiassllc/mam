package policy

import (
	"context"
	"errors"

	"github.com/ousiassllc/mam/backend/internal/domain/judgefeature"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service"
)

// JudgeFeaturesInput is the switches to store. Every one is required: an omitted one is off.
type JudgeFeaturesInput struct {
	ProjectID    string `json:"project_id"`
	AudioJudge   bool   `json:"audio_judge" jsonschema:"Judge が Take の音声も評価する"`
	Replan       bool   `json:"replan" jsonschema:"採用 Take に合わせた後続 Shot の修正案を出す（承認カード）"`
	RepairMemory bool   `json:"repair_memory" jsonschema:"過去の Repair の結果を次のプロンプト生成と Repair に使う"`
}

// JudgeFeaturesOutput is the saved switches.
type JudgeFeaturesOutput struct {
	ProjectID string `json:"project_id"`
	judgefeature.Features
}

func (h handlers) setJudgeFeatures(ctx context.Context, in JudgeFeaturesInput) (JudgeFeaturesOutput, error) {
	f, err := h.features.Set(ctx, in.ProjectID, judgefeature.Features{AudioJudge: in.AudioJudge, Replan: in.Replan, RepairMemory: in.RepairMemory})
	return JudgeFeaturesOutput{ProjectID: in.ProjectID, Features: f}, notFound(err)
}

// notFound turns the repository's "no such project" into the error of package service the tools report.
func notFound(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return service.ErrNotFound
	}
	return err
}
