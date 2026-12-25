// Package picture writes the ffmpeg filters that put the picture of a cut into the frame: the fit
// of a picture of another shape over a blurred background, and the slow camera move of a clip.
package picture

import (
	"fmt"
	"math"
	"strconv"
)

// Motion kinds: the camera move of a picture over the whole cut.
const (
	PushIn   = "push_in"
	PullOut  = "pull_out"
	PanLeft  = "pan_left"
	PanRight = "pan_right"
)

// Motion is a slow camera move on the picture of a cut. The zero value is none.
type Motion struct {
	// Kind is one of the Motion constants ("" for none).
	Kind string
	// Amount is the share the picture is enlarged by (0.1 is 10 %).
	Amount float64
	// Linear moves at a constant speed; otherwise the move starts and ends slowly (smoothstep).
	Linear bool
}

// The blurred background behind a picture of another shape is blurred at 1/blurScale of the frame:
// the same look as a blur of the full frame at a fraction of the time.
const (
	blurScale = 4
	blurSigma = 8
	// fitSlack is how many pixels a fitted picture may fall short of the frame and still count as
	// having its shape (941x1672 in 1080x1920 lacks less than one).
	fitSlack = 2.5
)

// Fills reports whether a srcW x srcH picture, scaled to fit, covers a w x h frame.
func Fills(srcW, srcH, w, h int) bool {
	if srcW <= 0 || srcH <= 0 {
		return true
	}
	scale := min(float64(w)/float64(srcW), float64(h)/float64(srcH))
	return float64(w)-float64(srcW)*scale < fitSlack && float64(h)-float64(srcH)*scale < fitSlack
}

// Fit is the part of a filter chain that puts the picture of input i (srcW x srcH) into a w x h
// frame. A picture of the frame's shape is scaled into it. One of another shape is laid over a
// blurred copy of itself that fills the frame (instead of black bars). move (the result of
// Motion.Filter) is applied to the scaled picture only: the blurred background stays still.
func Fit(i, srcW, srcH, w, h int, move string) string {
	if Fills(srcW, srcH, w, h) {
		return fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease%s,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", w, h, move, w, h)
	}
	return overBlurred(i, w, h, w, h, move, "(W-w)/2:(H-h)/2")
}

// overBlurred lays the picture of input i, fitted into fw x fh, at the overlay position at over its blurred copy that
// fills the w x h frame.
func overBlurred(i, w, h, fw, fh int, move, at string) string {
	bw, bh := max(w/blurScale&^1, 2), max(h/blurScale&^1, 2)
	return fmt.Sprintf("split=2[bg%d][fg%d];[bg%d]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,gblur=sigma=%d,scale=%d:%d,setsar=1[back%d];[fg%d]scale=%d:%d:force_original_aspect_ratio=decrease,setsar=1%s[front%d];[back%d][front%d]overlay=%s",
		i, i, i, bw, bh, bw, bh, blurSigma, w, h, i, i, fw, fh, move, i, i, i, at)
}

// Filter is the perspective filter (with a leading comma) that makes the move over a cut of seconds
// at fps, "" for none. perspective samples between pixels, so a slow move does not jerk as cropping
// by whole pixels does.
func (m Motion) Filter(seconds, fps float64) string {
	if m.Kind == "" || m.Amount <= 0 {
		return ""
	}
	// in counts the frames from 1.
	p := fmt.Sprintf("clip((in-1)/%d,0,1)", max(int(math.Round(seconds*fps))-1, 1))
	if !m.Linear {
		p = fmt.Sprintf("(%s*%s*(3-2*%s))", p, p, p)
	}
	a := strconv.FormatFloat(m.Amount, 'f', 4, 64)
	// zoom is how far the picture is enlarged at a frame; the window shown is W/zoom x H/zoom.
	zoom := "(1+" + a + ")"
	switch m.Kind {
	case PushIn:
		zoom = "(1+" + a + "*" + p + ")"
	case PullOut:
		zoom = "(1+" + a + "*(1-" + p + "))"
	}
	width, height := "W/"+zoom, "H/"+zoom
	left, top := "(W-"+width+")/2", "(H-"+height+")/2"
	switch m.Kind {
	case PanRight: // the window travels to the right
		left = "(W-" + width + ")*" + p
	case PanLeft:
		left = "(W-" + width + ")*(1-" + p + ")"
	}
	right, bottom := left+"+"+width, top+"+"+height
	return fmt.Sprintf(",perspective=x0='%s':y0='%s':x1='%s':y1='%s':x2='%s':y2='%s':x3='%s':y3='%s':interpolation=cubic:eval=frame",
		left, top, right, top, left, bottom, right, bottom)
}
