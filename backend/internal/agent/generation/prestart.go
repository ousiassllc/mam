package generation

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/generation/prestart"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// warnBeforeStart tells the user in the thread what to expect of the strategy (package prestart).
func (o *Orchestrator) warnBeforeStart(ctx context.Context, ref repository.ShotRef, s Strategy) {
	caps, _ := o.adapter.Config().VideoCaps(s.Primary.Model)
	prestart.Warner{Chat: o.chat, Free: o.freeDisk, Root: o.files.Root, Logger: o.logger}.Warn(ctx, ref,
		prestart.Run{Takes: s.Takes, ClipSeconds: s.DurationSeconds, Model: s.Primary.Model, Caps: caps})
}
