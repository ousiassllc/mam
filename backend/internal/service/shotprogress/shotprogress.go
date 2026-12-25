// Package shotprogress is the subscription to the progress of one Shot (GET /ws/shots/:id): the messages that follow, preceded by what the Shot is doing now.
// It is a package of its own because service is at its size limit.
package shotprogress

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/broker"
)

// Subscribe subscribes to the progress of the Shot read by getShot. The error of getShot is returned as it is.
//
// The subscription is made before the state is read, so a done / failed message published in between
// is received, not lost. A snapshot of a running Shot is queued only when no message has arrived
// since (that one is newer); "idle" goes behind them, as the last word on a Shot that is not running.
func Subscribe(ctx context.Context, progress *broker.Broker[generation.Progress], shotID string,
	getShot func(context.Context, string) (repository.ShotRef, error),
) (<-chan generation.Progress, func(), error) {
	ch, cancel := progress.SubscribeSend(shotID)
	ref, err := getShot(ctx, shotID)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	msg, running := snapshot(ref.Shot)
	progress.SendTo(ch, msg, running)
	return ch, cancel, nil
}

// snapshot is the progress message that matches the state of a Shot, and whether work is
// running on it. It uses the states the Shot card draws a Spinner for.
func snapshot(shot domain.Shot) (generation.Progress, bool) {
	p := generation.Progress{ShotID: shot.ID, Stage: generation.StageIdle}
	switch shot.State {
	case domain.ShotGenerating:
		p.Stage = generation.StageGenerating
	case domain.ShotJudging:
		p.Action, p.Stage = generation.ActionJudge, generation.StageJudging
	case domain.ShotRepairing:
		p.Action, p.Stage = generation.ActionRepair, generation.StageRepairing
	default:
		return p, false
	}
	return p, true
}
