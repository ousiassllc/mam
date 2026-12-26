// Package soundsync sets an Edit Timeline to the sound the Audio Director makes for it: the cut points and the telops
// to the narration, then the cut points to the beats of the music, and it places the sound effects of the cut.
package soundsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/sfx"
	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/editor/cutsync"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/hearing"
)

// Source is the cut the audio is made for and what is needed to render it again.
type Source struct {
	Version domain.EditTimelineVersion
	// Shots holds the facts of the Shot of each clip, by Shot ID.
	Shots map[string]editor.ShotFacts
	Tools media.Tools
	// Path is the file of a path relative to the assets directory.
	Path func(rel string) string
	// Cuts and Clips are what Render and Lip Sync take of a timeline; Shape is the delivery picture.
	Cuts   func(ctx context.Context, tl domain.EditTimeline) ([]media.Cut, error)
	Clips  func(ctx context.Context, tl domain.EditTimeline) ([]audiodirector.VideoClip, error)
	Shape  [2]int
	Logger *slog.Logger
}

// Sync is the sync of one run of the Audio Director.
type Sync struct {
	src   Source
	moved *domain.EditTimeline // nil while the cut is as it was
	dir   string               // holds the render of the moved cut
	note  string
}

// Prepare gives the run of in the sound effects of the cut and the hook that sets the cut to the sound.
func Prepare(in *audiodirector.Input, src Source) *Sync {
	s := &Sync{src: src}
	in.Cues = sfx.Cues(src.Version.Timeline, s.dialogue())
	in.Arrange = s.arrange
	return s
}

// Close removes the render of the moved cut.
func (s *Sync) Close() {
	if s.dir != "" {
		_ = os.RemoveAll(s.dir)
	}
}

// dialogue are the lines the Shots speak, by Shot ID.
func (s *Sync) dialogue() map[string]string {
	out := make(map[string]string, len(s.src.Shots))
	for id, f := range s.src.Shots {
		out[id] = f.Dialogue
	}
	return out
}

// fixed marks the clips the user cut: Editing MANUAL / LOCK, or In / Out or texts set by hand.
func (s *Sync) fixed() []bool {
	clips := s.src.Version.Timeline.Clips
	out := make([]bool, len(clips))
	for i, c := range clips {
		out[i] = s.src.Shots[c.ShotID].EditingFixed || c.Manual.Cut || c.Manual.Texts
	}
	return out
}

// heard is where the lines are spoken and where the beats of the music fall. A sound that cannot be listened to is
// left out: the audio is already made, and the sync is only an improvement of the cut.
func (s *Sync) heard(ctx context.Context, made []domain.AudioClip) (narration, dialogue []cutsync.Span, music []cutsync.Music, err error) {
	for _, a := range made {
		layer := a.LayerOf()
		if layer != domain.LayerNarration && layer != domain.LayerDialogue && layer != domain.LayerBGM {
			continue
		}
		var failed error
		switch layer {
		case domain.LayerBGM:
			var beats []float64
			if beats, failed = s.beats(ctx, a.Path); failed == nil && len(beats) > 0 {
				for i := range beats {
					beats[i] += a.StartSeconds
				}
				music = append(music, cutsync.Music{Start: a.StartSeconds, End: a.End(), Beats: beats})
			}
		case domain.LayerDialogue:
			// The whole sound of the line, silence and all: Lip Sync gives a line to the clip its sound is in.
			dialogue = append(dialogue, cutsync.Span{Start: a.StartSeconds, End: a.End(), Text: a.Text})
		default:
			var from, to float64
			if from, to, failed = hearing.SpeechBounds(ctx, s.src.Tools, s.src.Path(a.Path), a.DurationSeconds); failed == nil {
				narration = append(narration, cutsync.Span{Start: a.StartSeconds + from, End: a.StartSeconds + to, Text: a.Text})
			}
		}
		if failed != nil {
			if ctx.Err() != nil {
				return nil, nil, nil, ctx.Err()
			}
			s.src.Logger.Warn("sound sync: a sound cannot be listened to", "file", filepath.Base(a.Path), "err", failed)
		}
	}
	return narration, dialogue, music, nil
}

// beats are the beats of the music file at rel. The whole file is listened to: it is longer than the Scene it plays
// under, which alone may be too short to hear a tempo in.
func (s *Sync) beats(ctx context.Context, rel string) ([]float64, error) {
	seconds, err := s.src.Tools.AudioDuration(ctx, s.src.Path(rel))
	if err != nil {
		return nil, err
	}
	return hearing.Beats(ctx, s.src.Tools, s.src.Path(rel), seconds)
}

// arrange is audiodirector.Input.Arrange.
func (s *Sync) arrange(ctx context.Context, made []domain.AudioClip) (*audiodirector.Arranged, error) {
	narration, dialogue, music, err := s.heard(ctx, made)
	if err != nil {
		return nil, err
	}
	fixed := s.fixed()
	tl, voiced := cutsync.Narration(s.src.Version.Timeline, fixed, narration, dialogue)
	tl, beats := cutsync.Beats(tl, fixed, music, narration, dialogue, voiced.Held...)
	if voiced.Cuts+voiced.Telops+beats == 0 {
		return nil, nil
	}
	arranged, err := s.render(ctx, tl)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil:
		s.src.Logger.Warn("sound sync: the moved cut cannot be rendered, the cut stays as it was", "err", err)
		s.note = "編集をナレーションと BGM に合わせられませんでした（調整した映像を描けなかったため、編集はそのままです）"
		return nil, nil
	}
	s.note = fmt.Sprintf("ナレーションと BGM に合わせて編集を調整しました（ナレーションに寄せたカット %d 箇所・テロップ %d 件、ビートに寄せたカット %d 箇所）", voiced.Cuts, voiced.Telops, beats)
	return arranged, nil
}

// render makes the moved timeline the cut of the run.
func (s *Sync) render(ctx context.Context, tl domain.EditTimeline) (*audiodirector.Arranged, error) {
	tl, err := tl.Normalize()
	if err != nil {
		return nil, err
	}
	cuts, err := s.src.Cuts(ctx, tl)
	if err != nil {
		return nil, err
	}
	clips, err := s.src.Clips(ctx, tl)
	if err != nil {
		return nil, err
	}
	if s.dir, err = os.MkdirTemp("", "mam-sync-"); err != nil {
		return nil, err
	}
	dst := filepath.Join(s.dir, "rough.mp4")
	info, err := s.src.Tools.Render(ctx, cuts, media.RenderOptions{Draft: true, Shape: s.src.Shape}, dst)
	if err != nil {
		return nil, err
	}
	s.moved = &tl
	return &audiodirector.Arranged{Rough: dst, HasSound: info.HasAudio, Clips: clips, Cues: sfx.Cues(tl, s.dialogue())}, nil
}

// Store saves Edit Timeline versions (repository.EditorRepository).
type Store interface {
	SaveEditTimeline(ctx context.Context, projectID, branchID, baseID string, tl domain.EditTimeline) (domain.EditTimelineVersion, error)
}

// Save stores the moved cut as the next version and makes audio the Audio Timeline of it. It stores nothing when the
// cut is as it was. The notes say what was moved, or that it could not be.
func (s *Sync) Save(ctx context.Context, store Store, audio *domain.AudioTimeline) (notes []string, err error) {
	if s.moved == nil {
		if s.note != "" {
			return []string{s.note}, nil
		}
		return nil, nil
	}
	v := s.src.Version
	next, err := store.SaveEditTimeline(ctx, v.ProjectID, v.BranchID, v.ID, *s.moved)
	if err != nil {
		return nil, err
	}
	audio.EditTimelineID = next.ID
	return []string{s.note}, nil
}

// Locks reads the parameter locks of a Project.
type Locks interface {
	ProjectLocks(ctx context.Context, projectID string) (domain.ParameterLocks, error)
}

// AudioStore reads the latest Audio Timeline.
type AudioStore interface {
	LatestAudioTimeline(ctx context.Context, projectID, branchID string) (domain.AudioTimelineVersion, error)
}

// FixMusic holds the BGM when the Project's Music is MANUAL or LOCK (spec/spec.md §6): the Audio Director carries over
// the BGM of the latest Audio Timeline, whose files are still there, instead of planning and making it again. notFound
// is the error of the store for a Project without one.
func FixMusic(ctx context.Context, locks Locks, audio AudioStore, exists func(rel string) bool, notFound error, projectID, branchID string, in *audiodirector.Input) error {
	l, err := locks.ProjectLocks(ctx, projectID)
	if err != nil {
		return err
	}
	if l.Mode(domain.ParamMusic) == domain.LockAuto {
		return nil
	}
	in.MusicFixed = true
	prev, err := audio.LatestAudioTimeline(ctx, projectID, branchID)
	if errors.Is(err, notFound) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, c := range prev.Timeline.Clips {
		if c.LayerOf() == domain.LayerBGM && exists(c.Path) {
			in.FixedBGM = append(in.FixedBGM, c)
		}
	}
	return nil
}
