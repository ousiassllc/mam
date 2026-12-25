package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media/flare"
	"github.com/ousiassllc/mam/backend/internal/media/graphfile"
	"github.com/ousiassllc/mam/backend/internal/media/look"
	"github.com/ousiassllc/mam/backend/internal/media/overlay"
	"github.com/ousiassllc/mam/backend/internal/media/picture"
)

// Video codecs Render writes.
const (
	CodecH264 = "h264"
	CodecH265 = "h265"
	CodecVP9  = "vp9"
)

// Cut is a part of a video file placed on the timeline of Render.
type Cut struct {
	Path       string
	Start, End float64
	// Transition is how the cut follows the previous one: "" or "cut" is a hard cut, otherwise
	// the name of an ffmpeg xfade transition ("fade", "fadeblack", "dissolve").
	Transition string
	// Fallback is the xfade used when this ffmpeg lacks Transition ("": fail and say so).
	Fallback string
	// Overlap is the length of the transition in seconds. It is shortened to half of the shorter
	// of the two cuts it joins.
	Overlap float64
	// Caption is the text drawn over the cut ("" for none); ffmpeg needs the drawtext filter.
	Caption string
	// Texts are the text elements drawn over the cut, normalized (textel.Normalize).
	Texts []textel.Element
	// Motion is the camera move of the picture; the texts do not move with it.
	Motion picture.Motion
	// Crop takes away the black bars baked into the source.
	Crop editfx.Crop
	// Look is the colour grade under the texts.
	Look editfx.Look
	// Overlay is the light laid over the picture, under the texts.
	Overlay flare.Spec
	// EndCard lays the picture and the texts out as the closing card.
	EndCard bool
	// RichText draws the texts as images instead of with drawtext.
	RichText bool
	// CaptionAnimation is how the caption enters ("" at once).
	CaptionAnimation textel.Animation
}

// text is what is written over the cut.
func (c Cut) text() overlay.Text {
	return overlay.Text{Caption: c.Caption, Elements: c.Texts, CaptionAnimation: c.CaptionAnimation, Rich: c.RichText, EndCard: c.EndCard}
}

// Length is the duration of the cut in seconds.
func (c Cut) Length() float64 { return c.End - c.Start }

// RenderOptions choose the output of Render.
type RenderOptions struct {
	// Width and Height are the size of the picture; zero takes the size of the first cut. Cuts
	// of another shape are scaled to fit and laid over a blurred copy of themselves.
	Width, Height int
	// Shape is the delivery picture (zero: none) whose aspect ratio the frame takes when Width and
	// Height are zero and the first cut has another one: the preview is then framed as the export.
	// The short side stays that of the first cut.
	Shape [2]int
	// Codec is CodecH264 (the default), CodecH265 or CodecVP9.
	Codec string
	// Audio is a finished audio file to lay under the picture. Empty keeps the sound of the cuts,
	// when every cut has some.
	Audio string
	// Draft trades size for speed (the preview of the Rough Cut).
	Draft bool
}

// Render cuts the segments out of their files and joins them in order with the transition each
// cut asks for (Edit Timeline of F-18 Simple), into one video at dst. The file appears at dst
// only when ffmpeg succeeded. A cut that runs past the end of its file is cut at the end of
// the file.
func (t Tools) Render(ctx context.Context, cuts []Cut, opt RenderOptions, dst string) (Info, error) {
	if len(cuts) == 0 {
		return Info{}, errors.New("render: no cut")
	}
	infos := make([]Info, len(cuts))
	clamped := make([]Cut, len(cuts))
	seconds := 0.0
	for i, c := range cuts {
		info, err := t.Probe(ctx, c.Path)
		if err != nil {
			return Info{}, err
		}
		c.End = min(c.End, info.Duration)
		if c.Start < 0 || c.Length() <= 0 {
			return Info{}, fmt.Errorf("render: cut %d is empty (%.3f-%.3f s of %.3f s)", i+1, c.Start, c.End, info.Duration)
		}
		infos[i], clamped[i] = info, c
		seconds += c.Length()
	}
	w, h := opt.Width, opt.Height
	if w == 0 || h == 0 {
		w, h = frameSize(infos[0], opt.Shape)
	}
	// work holds what ffmpeg reads besides the inputs: the filter graph and the drawn texts.
	work, err := os.MkdirTemp("", "mam-render-")
	if err != nil {
		return Info{}, fmt.Errorf("render: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	// over are the filters that follow the fitted picture of each cut: the look, the light and the texts.
	over := make([]string, len(clamped))
	for i, c := range clamped {
		light, err := flare.Filters(work, i, c.Overlay, w, h, infos[0].FPS, c.Length())
		if err != nil {
			return Info{}, fmt.Errorf("render: %w", err)
		}
		over[i] = look.Filters(i, c.Look, infos[i].ColorSpace) + light
		if strings.TrimSpace(c.Caption) == "" && len(c.Texts) == 0 {
			continue
		}
		texts, err := overlay.Cut(work, i, c.text(), w, h, infos[0].FPS, c.Length())
		if err != nil {
			return Info{}, fmt.Errorf("render: %w", err)
		}
		over[i] += texts
	}
	graph, nativeAudio := renderGraph(clamped, infos, w, h, opt.Audio == "", over)
	args := make([]string, 0, 2*len(clamped)+24)
	for _, c := range clamped {
		args = append(args, "-i", c.Path)
	}
	if opt.Audio != "" {
		args = append(args, "-i", opt.Audio)
	}
	out := []string{"-map", "[v]"}
	switch {
	case opt.Audio != "":
		out = append(out, "-map", fmt.Sprintf("%d:a", len(clamped)), "-shortest")
	case nativeAudio:
		out = append(out, "-map", "[a]")
	}
	audioOut := opt.Audio != "" || nativeAudio
	codecArgs, format, err := codecArguments(opt.Codec, audioOut, opt.Draft)
	if err != nil {
		return Info{}, err
	}
	err = graphfile.Run(work, graph, args, append(out, codecArgs...), func(args []string) error {
		return t.write(ctx, dst, format, seconds, args)
	})
	if err != nil && fallBack(clamped, err) {
		return t.Render(ctx, clamped, opt, dst)
	}
	if err != nil {
		return Info{}, explainTransition(clamped, err)
	}
	return t.Probe(ctx, dst)
}

// frameSize is the frame of a Render that was given no size: the first cut's, or, when that has
// another aspect ratio than shape, shape's ratio at the first cut's short side.
func frameSize(first Info, shape [2]int) (w, h int) {
	w, h = first.Width&^1, first.Height&^1
	if shape[0] <= 0 || shape[1] <= 0 || picture.Fills(first.Width, first.Height, shape[0], shape[1]) {
		return w, h
	}
	scale := float64(min(w, h)) / float64(min(shape[0], shape[1]))
	return int(math.Round(float64(shape[0])*scale)) &^ 1, int(math.Round(float64(shape[1])*scale)) &^ 1
}

// explainTransition says, when ffmpeg failed on a transition it does not know, which one and what
// ffmpeg has it: a system ffmpeg older than the downloaded one lacks the newest two.
func explainTransition(cuts []Cut, err error) error {
	for i, c := range cuts {
		if lacks(cuts, i, err) {
			return fmt.Errorf("この ffmpeg には Transition %s がありません（zoomin は ffmpeg 5.0 以上、coverleft は 6.1 以上が必要です）: %w", c.Transition, err)
		}
	}
	return err
}

// lacks reports whether ffmpeg failed because it does not know the transition into cut i.
func lacks(cuts []Cut, i int, err error) bool {
	return overlapOf(cuts, i) > 0 && strings.Contains(err.Error(), "'"+cuts[i].Transition+"'")
}

// fallBack replaces, in place, the transitions ffmpeg does not know by their fallback; false when none has one.
func fallBack(cuts []Cut, err error) bool {
	found := false
	for i := range cuts {
		if c := &cuts[i]; c.Fallback != "" && lacks(cuts, i, err) {
			c.Transition, c.Fallback, found = c.Fallback, "", true
		}
	}
	return found
}

// codecArguments are the encoder arguments of the codec and the container format it goes in.
func codecArguments(codec string, audio, draft bool) (args []string, format string, err error) {
	switch codec {
	case "", CodecH264:
		preset, crf := "medium", "18"
		if draft {
			preset, crf = "veryfast", "23"
		}
		args = []string{"-c:v", "libx264", "-preset", preset, "-crf", crf, "-pix_fmt", "yuv420p", "-movflags", "+faststart"}
		format = "mp4"
		if audio {
			args = append(args, "-c:a", "aac", "-b:a", "192k")
		}
	case CodecH265:
		args = []string{"-c:v", "libx265", "-preset", "medium", "-crf", "22", "-x265-params", "log-level=error", "-tag:v", "hvc1", "-pix_fmt", "yuv420p", "-movflags", "+faststart"}
		format = "mp4"
		if audio {
			args = append(args, "-c:a", "aac", "-b:a", "192k")
		}
	case CodecVP9:
		args = []string{"-c:v", "libvpx-vp9", "-crf", "32", "-b:v", "0", "-row-mt", "1", "-pix_fmt", "yuv420p"}
		format = "webm"
		if audio {
			args = append(args, "-c:a", "libopus", "-b:a", "128k")
		}
	default:
		return nil, "", fmt.Errorf("render: unknown codec %q", codec)
	}
	if !audio {
		args = append(args, "-an")
	}
	return args, format, nil
}

// overlapOf is the transition length of cut i (0 for a hard cut and for the first cut).
func overlapOf(cuts []Cut, i int) float64 {
	if i == 0 || cuts[i].Transition == "" || cuts[i].Transition == "cut" {
		return 0
	}
	return min(cuts[i].Overlap, cuts[i-1].Length()/2, cuts[i].Length()/2)
}

// renderGraph builds the filter graph of Render: the picture comes out as [v], and, when native
// is set and every cut has sound, the sound as [a] (reported by the second result).
func renderGraph(cuts []Cut, infos []Info, w, h int, native bool, over []string) (graph string, audio bool) {
	audio = native
	for _, in := range infos {
		audio = audio && in.HasAudio
	}
	var parts []string
	for i, c := range cuts {
		// The move comes before the texts, which stay still.
		move := c.Motion.Filter(c.Length(), infos[0].FPS)
		// The picture of an end card keeps clear of its texts.
		var area image.Rectangle
		if c.EndCard {
			area = overlay.PictureArea(c.text(), w, h)
		}
		parts = append(parts, fmt.Sprintf(
			"[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS,fps=%s,settb=AVTB,%s,setsar=1,format=yuv420p%s[v%d]",
			i, sec(c.Start), sec(c.End), infos[0].FrameRate, picture.Frame(i, infos[i].Width, infos[i].Height, w, h, c.Crop, move, area), over[i], i))
		if audio {
			parts = append(parts, fmt.Sprintf(
				"[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo[a%d]",
				i, sec(c.Start), sec(c.End), i))
		}
	}
	if len(cuts) == 1 {
		parts = append(parts, "[v0]null[v]")
		if audio {
			parts = append(parts, "[a0]anull[a]")
		}
		return strings.Join(parts, ";"), audio
	}
	video, sound := "v0", "a0"
	elapsed := cuts[0].Length()
	for i := 1; i < len(cuts); i++ {
		outV, outA := fmt.Sprintf("x%d", i), fmt.Sprintf("y%d", i)
		if i == len(cuts)-1 {
			outV, outA = "v", "a"
		}
		if ov := overlapOf(cuts, i); ov > 0 {
			parts = append(parts, fmt.Sprintf("[%s][v%d]xfade=transition=%s:duration=%s:offset=%s[%s]", video, i, cuts[i].Transition, sec(ov), sec(elapsed-ov), outV))
			if audio {
				parts = append(parts, fmt.Sprintf("[%s][a%d]acrossfade=d=%s:c1=tri:c2=tri[%s]", sound, i, sec(ov), outA))
			}
			elapsed += cuts[i].Length() - ov
		} else {
			parts = append(parts, fmt.Sprintf("[%s][v%d]concat=n=2:v=1:a=0[%s]", video, i, outV))
			if audio {
				parts = append(parts, fmt.Sprintf("[%s][a%d]concat=n=2:v=0:a=1[%s]", sound, i, outA))
			}
			elapsed += cuts[i].Length()
		}
		video, sound = outV, outA
	}
	return strings.Join(parts, ";"), audio
}

// RenderedDuration is the length of the video Render makes from the cuts.
func RenderedDuration(cuts []Cut) float64 {
	total := 0.0
	for i, c := range cuts {
		total += c.Length() - overlapOf(cuts, i)
	}
	return total
}
