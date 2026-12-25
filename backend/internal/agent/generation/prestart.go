package generation

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/generation/draftplan"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/prestart"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// warnBeforeStart tells the user in the thread what to expect of the strategy (package prestart).
func (o *Orchestrator) warnBeforeStart(ctx context.Context, ref repository.ShotRef, s Strategy) {
	cfg := o.adapter.Config()
	caps, _ := cfg.VideoCaps(s.Primary.Model)
	note := ""
	if s.Mark.Stage == draft.StageDraft {
		note = draftplan.Notice(cfg, s.Policy, s.Primary, s.Takes, s.DurationSeconds)
	}
	prestart.Warner{Chat: o.chat, Free: o.freeDisk, Root: o.files.Root, Logger: o.logger}.Warn(ctx, ref,
		prestart.Run{Takes: s.Takes, ClipSeconds: s.DurationSeconds, Model: s.Primary.Model, Caps: caps, Note: note})
}
