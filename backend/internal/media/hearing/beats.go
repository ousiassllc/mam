package hearing

import (
	"context"
	"encoding/binary"
	"math"
	"strconv"

	"github.com/ousiassllc/mam/backend/internal/media"
)

// The tempo estimate. The envelope has frameRate frames a second; tempi from minBPM to maxBPM are looked for, the
// ones near preferredBPM first (an autocorrelation peaks at half and double the tempo too).
const (
	sampleRate   = 11025
	frameRate    = 100
	minBPM       = 70.0
	maxBPM       = 180.0
	preferredBPM = 120.0
	// minPeriodicity is the share of the onset energy that has to repeat with the beat; below it there is no clear beat.
	minPeriodicity = 0.2
	// minRise is the least jump of the level that counts as an onset: the ripple of a sustained sound stays under it.
	minRise = 0.2
	// maxMusicSeconds bounds what is decoded.
	maxMusicSeconds = 120.0
)

// Beats are the seconds of the beats of the music at path, which is seconds long: its tempo and phase are estimated
// from the rises of its loudness, and a steady tempo is assumed. A sound without a clear beat has none.
func Beats(ctx context.Context, t media.Tools, path string, seconds float64) ([]float64, error) {
	seconds = min(seconds, maxMusicSeconds)
	raw, _, err := t.Listen(ctx, path, seconds, "-t", strconv.FormatFloat(seconds, 'f', 3, 64), "-ac", "1", "-ar", strconv.Itoa(sampleRate), "-f", "f32le", "pipe:1")
	if err != nil {
		return nil, err
	}
	samples := make([]float32, len(raw)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	return beatsOf(samples, sampleRate), nil
}

// onsets is how much louder each frame is than the one before (0 when it is not). The difference of neighbouring
// samples is measured, which stresses the drums over a sustained bass.
func onsets(samples []float32, rate int) []float64 {
	n := len(samples) * frameRate / rate
	out := make([]float64, n)
	last := 0.0
	for i := range n {
		from, to := i*rate/frameRate, (i+1)*rate/frameRate
		energy := 0.0
		for j := max(from, 1); j < to; j++ {
			d := float64(samples[j] - samples[j-1])
			energy += d * d
		}
		level := math.Log1p(1000 * math.Sqrt(energy/float64(to-from)))
		if i > 0 && level-last >= minRise {
			out[i] = level - last
		}
		last = level
	}
	return out
}

// beatsOf estimates the beats of the samples.
func beatsOf(samples []float32, rate int) []float64 {
	env := onsets(samples, rate)
	shortest, longest := int(math.Floor(60*frameRate/maxBPM)), int(math.Ceil(60*frameRate/minBPM))
	if len(env) < 4*longest {
		return nil // too short to hear a tempo
	}
	mean := 0.0
	for _, v := range env {
		mean += v
	}
	mean /= float64(len(env))
	corr := func(lag int) float64 {
		sum := 0.0
		for i := lag; i < len(env); i++ {
			sum += (env[i] - mean) * (env[i-lag] - mean)
		}
		return sum / float64(len(env)-lag)
	}
	power := corr(0)
	if power < 1e-6 {
		return nil // nothing rises: a sustained sound or silence
	}
	best, score, periodicity := 0, 0.0, 0.0
	for lag := shortest; lag <= longest; lag++ {
		// A beat does not fall on the frames evenly: the neighbouring lags count with it.
		c := (max(corr(lag-1), 0) + 2*max(corr(lag), 0) + max(corr(lag+1), 0)) / 2
		octave := math.Log2(60 * frameRate / float64(lag) / preferredBPM)
		if s := c * math.Exp(-0.5*octave*octave/(0.7*0.7)); s > score {
			best, score, periodicity = lag, s, c/power
		}
	}
	if best == 0 || periodicity < minPeriodicity {
		return nil
	}
	period, phase := fit(env, float64(best))
	var beats []float64
	for at := phase; at < float64(len(env)); at += period {
		beats = append(beats, at/frameRate)
	}
	return beats
}

// fit refines the period (in frames) around lag and finds the phase whose beats fall on the most onsets: an error of
// a fraction of a frame in the period would drift over a whole piece.
func fit(env []float64, lag float64) (period, phase float64) {
	at := func(i int) float64 {
		if i < 0 || i >= len(env) {
			return 0
		}
		return env[i]
	}
	best := -1.0
	for p := lag - 1; p <= lag+1; p += 0.05 {
		for ph := 0.0; ph < p; ph += 0.5 {
			sum, n := 0.0, 0
			for t := ph; t < float64(len(env)); t += p {
				i := int(math.Round(t))
				sum += at(i) + 0.5*(at(i-1)+at(i+1))
				n++
			}
			if score := sum / float64(n); score > best+1e-12 {
				best, period, phase = score, p, ph
			}
		}
	}
	return period, phase
}
