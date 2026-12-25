// Package avsync gives the AI Video Judge the sound of a Take: what the file holds, the clip the model
// listens to, what it is asked about it and what ends up in the result.
package avsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/avmetric"
	"github.com/ousiassllc/mam/backend/internal/media"
)

// Evaluation dimensions of the sound; they exist only when the model was given the sound.
const (
	// DimAudioVisualMatch is whether sound effects, music, narration and voices fit the picture in time and mood.
	DimAudioVisualMatch domain.JudgeDimension = "audio_visual_match"
	// DimAudioContent is whether what is heard is what the Shot asks for (lines, narration, effects, music).
	DimAudioContent domain.JudgeDimension = "audio_content"
)

// Tools is the part of ffmpeg / ffprobe the sound is read with. *media.Tools implements it.
type Tools interface {
	Probe(ctx context.Context, path string) (media.Info, error)
	MeasureLoudness(ctx context.Context, path string, targetLUFS float64) (media.Loudness, error)
	ExtractAudio(ctx context.Context, src, dst string, seconds float64) error
}

// Sound is the sound of one Take. A nil *Sound means the audio evaluation is off: every method then
// leaves the Judge as it was.
type Sound struct {
	metric   avmetric.Audio
	clip     []byte // nil: there is nothing to listen to
	dialogue string
}

// Source returns what gives the Runner the sound of a Take: nil while the Project has the evaluation
// off. It never fails the Judge: sound that cannot be read is recorded as such.
func Source(enabled func(ctx context.Context, projectID string) bool, tools Tools, logger *slog.Logger) func(context.Context, string, []byte, string) *Sound {
	return func(ctx context.Context, projectID string, shotSpec []byte, videoPath string) *Sound {
		if !enabled(ctx, projectID) {
			return nil
		}
		shot := domain.Shot{ShotSpec: shotSpec}
		frame, _ := shot.Storyboard()
		s, err := analyze(ctx, tools, videoPath)
		if err != nil && ctx.Err() == nil {
			logger.Warn("audio of the take could not be read", "video", filepath.Base(videoPath), "err", err)
		}
		s.dialogue = strings.TrimSpace(frame.Dialogue)
		return s
	}
}

func analyze(ctx context.Context, tools Tools, videoPath string) (*Sound, error) {
	s := &Sound{metric: avmetric.Audio{Status: avmetric.Unreadable}}
	if tools == nil {
		return s, errors.New("avsync: ffmpeg is not available")
	}
	info, err := tools.Probe(ctx, videoPath)
	if err != nil {
		return s, err
	}
	s.metric.Seconds, s.metric.HasTrack = info.Duration, info.HasAudio
	if !info.HasAudio {
		s.metric.Status = avmetric.NoTrack
		return s, nil
	}
	loudness, err := tools.MeasureLoudness(ctx, videoPath, -14)
	switch {
	case err == nil:
		s.metric.LoudnessLUFS = &loudness.Integrated
	case !errors.Is(err, media.ErrSilent): // a silent track is still a sound to judge
		return s, err
	}
	dir, err := os.MkdirTemp("", "mam-audio-")
	if err != nil {
		return s, fmt.Errorf("audio directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	out := filepath.Join(dir, "take.wav")
	if err := tools.ExtractAudio(ctx, videoPath, out, info.Duration); err != nil {
		return s, err
	}
	if s.clip, err = os.ReadFile(out); err != nil { // #nosec G304 -- the file ffmpeg just wrote into our temporary directory
		return s, fmt.Errorf("read audio: %w", err)
	}
	s.metric.Status = avmetric.NotHeard // until the model says it heard it
	return s, nil
}

// Clips are the sound the model is given.
func (s *Sound) Clips() []llm.Audio {
	if s == nil || s.clip == nil {
		return nil
	}
	return []llm.Audio{{MimeType: "audio/wav", Data: s.clip, Caption: "Audio track of the Take"}}
}

// Prompt is what the Judge is asked about the sound, appended to its request.
func (s *Sound) Prompt() string {
	if s == nil || s.clip == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nAUDIO: the audio track of the Take (%.1f seconds) is attached. Judge it together with the picture, in two additional dimensions: \"%s\" (do sound effects, music, narration and voices fit what is seen, in timing and mood) and \"%s\" (are the lines, narration, effects and music what the shot asks for). Also report lip_sync from what you hear.",
		s.metric.Seconds, DimAudioVisualMatch, DimAudioContent)
	if s.metric.LoudnessLUFS == nil {
		b.WriteString(" The track was measured as silent.")
	}
	if s.dialogue != "" {
		fmt.Fprintf(&b, "\nLine of the storyboard that should be heard: %q", s.dialogue)
	}
	b.WriteString("\nAdd to your JSON object: \"audio\": {\"heard\": true only if you actually received and listened to the audio, \"transcript\": \"the words you hear, in their language; empty when nobody speaks\"}.")
	return b.String()
}

// Dimension reports whether d is a dimension of the sound while the evaluation is on. Result removes
// their Issues again when the model did not hear the Take.
func (s *Sound) Dimension(d domain.JudgeDimension) bool {
	return s != nil && slices.Contains([]domain.JudgeDimension{DimAudioVisualMatch, DimAudioContent}, d)
}

// Answer is what the model reports about the sound.
type Answer struct {
	Heard      bool   `json:"heard"`
	Transcript string `json:"transcript"`
}

// Result is the metric of the Take after the model answered, and the Issues that may stand: without
// the sound, nothing the model says about it counts.
func (s *Sound) Result(a *Answer, issues []domain.JudgeIssue) (*avmetric.Audio, []domain.JudgeIssue) {
	if s == nil {
		return nil, issues
	}
	m := s.metric
	if s.clip != nil && a != nil && a.Heard {
		m.Status, m.Transcript = avmetric.Evaluated, strings.TrimSpace(a.Transcript)
		return &m, issues
	}
	return &m, slices.DeleteFunc(issues, func(is domain.JudgeIssue) bool {
		return is.Dimension == DimAudioVisualMatch || is.Dimension == DimAudioContent
	})
}

// SummaryLine is the line of the chat summary about the sound ("" when it was not evaluated at all).
func SummaryLine(m *avmetric.Audio) string {
	if m == nil {
		return ""
	}
	return "\n音声: " + m.Status.Label()
}
