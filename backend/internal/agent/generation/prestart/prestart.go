// Package prestart tells the user in the chat thread what to expect of a generation that is about to start: a disk that may fill up, and a
// Shot that is longer than the model can make. Generation still starts. It is a package of its own because generation is at its size limit.
package prestart

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// bytesPerVideoSecond is the assumed size of one second of generated video (about 16 Mbit/s: the
// 1080p clips of the models). It is only used to warn before the disk fills up.
const bytesPerVideoSecond = 2 << 20

// Chat posts a message to the thread of a Project.
type Chat interface {
	Announce(ctx context.Context, projectID string, m domain.ChatMessage) error
}

// Warner posts the warnings.
type Warner struct {
	Chat Chat
	// Free reports the free disk space at Root.
	Free   func(path string) (uint64, error)
	Root   string
	Logger *slog.Logger
}

// Run is the generation that is about to start.
type Run struct {
	Takes       int
	ClipSeconds float64 // length of each clip the model is asked for
	Model       domain.ModelName
	Caps        modeladapter.VideoCapabilities // of Model
	Note        string                         // posted as it is when set (a draft generation and its estimate)
}

// Warn posts what applies to the run of the Shot.
func (w Warner) Warn(ctx context.Context, ref repository.ShotRef, run Run) {
	w.shortClip(ctx, ref, run)
	w.lowDisk(ctx, ref, run)
	if run.Note != "" {
		w.post(ctx, ref, domain.ChatMessage{Role: domain.RoleAssistant, Kind: domain.KindText, Content: ref.Label() + ": " + run.Note})
	}
}

// shortClip warns that the clip is shorter than the Shot was planned, because the model cannot make it longer.
func (w Warner) shortClip(ctx context.Context, ref repository.ShotRef, run Run) {
	n := len(run.Caps.Durations)
	if run.Caps.AudioLength || n == 0 || run.Caps.Durations[n-1] >= ref.Shot.Duration-1e-9 {
		return
	}
	w.post(ctx, ref, domain.ChatMessage{
		Role: domain.RoleAssistant, Kind: domain.KindText,
		Content: fmt.Sprintf("%s の企画尺 %.1f 秒は %s の最長 %.1f 秒を超えるため、%.1f 秒で生成します。足りない分は Shot を分けるか追加して補ってください。",
			ref.Label(), ref.Shot.Duration, run.Model, run.Caps.Durations[n-1], run.ClipSeconds),
	})
}

// lowDisk warns when the free space of the assets volume is smaller than what the Takes are expected to take. The estimate is rough
// (non-functional.md §4 "警告してから生成を開始する").
func (w Warner) lowDisk(ctx context.Context, ref repository.ShotRef, run Run) {
	need := uint64(float64(run.Takes) * run.ClipSeconds * bytesPerVideoSecond)
	free, err := w.Free(w.Root)
	if err != nil {
		w.Logger.Warn("read free disk space failed", "err", err)
		return
	}
	if free >= need {
		return
	}
	w.post(ctx, ref, domain.ChatMessage{
		Role: domain.RoleAssistant, Kind: domain.KindText, RefType: domain.RefSettings,
		Content: fmt.Sprintf("ディスクの空き容量が少ない可能性があります（%s の生成に約 %s 必要な見込みに対し、空きは %s）。"+
			"不要な Take は設定画面からアーカイブできます。", ref.Label(), domain.FormatBytes(need), domain.FormatBytes(free)),
	})
}

func (w Warner) post(ctx context.Context, ref repository.ShotRef, notice domain.ChatMessage) {
	if err := w.Chat.Announce(ctx, ref.ProjectID, notice); err != nil {
		w.Logger.Error("post generation warning failed", "shot_id", ref.Shot.ID, "err", err)
	}
}
