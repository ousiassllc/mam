// Package judgefeatures is the optional abilities of the AI Video Judge and the Repair Agent per
// Project (spec/spec.md §12.6, §12.7, §13.1): the switches, the memory of past repairs and the replanning
// of the following Shots. Everything is off until the user switches it on.
package judgefeatures

import (
	"context"
	"log/slog"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/judge/avsync"
	"github.com/ousiassllc/mam/backend/internal/agent/repair/repairmemory"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/judgefeature"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/judgefeaturerepo"
	"github.com/ousiassllc/mam/backend/internal/repository/repairmemrepo"
)

// ErrNotFound means there is no such Project.
var ErrNotFound = repository.ErrNotFound

// Service is safe for concurrent use.
type Service struct {
	db       *repository.DB
	features *judgefeaturerepo.Repository
	announce func(ctx context.Context, projectID, text string)
	logger   *slog.Logger
}

// New returns a Service. announce records a change in the thread of the Project; logger may be nil.
func New(db *repository.DB, announce func(ctx context.Context, projectID, text string), logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{db: db, features: judgefeaturerepo.New(db), announce: announce, logger: logger}
}

// Get returns the switches of the Project or ErrNotFound.
func (s *Service) Get(ctx context.Context, projectID string) (judgefeature.Features, error) {
	return s.features.Get(ctx, projectID)
}

// Set stores the switches of the Project and records them in the thread.
func (s *Service) Set(ctx context.Context, projectID string, f judgefeature.Features) (judgefeature.Features, error) {
	if err := s.features.Set(ctx, projectID, f); err != nil {
		return judgefeature.Features{}, err
	}
	s.announce(ctx, projectID, "Judge の拡張機能を変更しました: "+describe(f))
	return f, nil
}

func describe(f judgefeature.Features) string {
	on := func(b bool) string {
		if b {
			return "オン"
		}
		return "オフ"
	}
	return strings.Join([]string{"音声の評価 " + on(f.AudioJudge), "後続カットの修正案 " + on(f.Replan), "修正履歴の再利用 " + on(f.RepairMemory)}, " / ")
}

// enabled reads the switches for an agent: a failed read is logged and reads as off.
func (s *Service) enabled(ctx context.Context, projectID string) judgefeature.Features {
	f, err := s.features.Get(ctx, projectID)
	if err != nil && ctx.Err() == nil {
		s.logger.Error("read judge features failed", "project_id", projectID, "err", err)
	}
	return f
}

// AudioJudge tells whether the Judge evaluates the sound of the Takes of the Project.
func (s *Service) AudioJudge(ctx context.Context, projectID string) bool {
	return s.enabled(ctx, projectID).AudioJudge
}

// Sound gives the Judge the sound of a Take of a Project that has the audio evaluation on; tools may be nil
// (no ffmpeg: the result says the sound could not be read).
func (s *Service) Sound(tools *media.Tools) func(context.Context, string, []byte, string) *avsync.Sound {
	var t avsync.Tools
	if tools != nil {
		t = tools
	}
	return avsync.Source(s.AudioJudge, t, s.logger)
}

// Memory is what the past repairs of the Project came to (repairmemory.Text); "" when the Project has
// the memory off or nothing to remember.
func (s *Service) Memory(ctx context.Context, projectID string) string {
	if !s.enabled(ctx, projectID).RepairMemory {
		return ""
	}
	attempts, err := repairmemrepo.Attempts(ctx, s.db, projectID)
	if err != nil {
		s.logger.Error("read repair memory failed", "project_id", projectID, "err", err)
		return ""
	}
	return repairmemory.Text(attempts)
}

// notice posts an AI message that does not block the Project.
type notice = func(ctx context.Context, projectID string, m domain.ChatMessage) error
