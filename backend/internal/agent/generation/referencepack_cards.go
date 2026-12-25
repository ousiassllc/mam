package generation

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/generation/packbuild"
)

// announceKeyframes posts the cards of the images of the build to the chat.
func (o *Orchestrator) announceKeyframes(ctx context.Context, b *packbuild.Build) {
	for _, card := range b.Cards() {
		if err := o.chat.Announce(context.WithoutCancel(ctx), b.Ref.ProjectID, card); err != nil {
			o.logger.Error("post keyframe card failed", "asset_id", card.RefID, "err", err)
		}
	}
}
