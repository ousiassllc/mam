// Package mix builds the end of the filter graph that sums the tracks of the audio mix, ducking the music under the
// speech.
package mix

import (
	"fmt"
	"strings"
)

// The ducking of the music under the speech (sidechaincompress). The speech of TTS sits around -20 to -16 dBFS, about
// 15 dB above DuckThreshold, so that DuckRatio takes some 12 dB off the music while a line is spoken. The attack is
// short enough not to mask the first syllable and the release long enough not to pump between words.
const (
	DuckThreshold = 0.02 // linear, about -34 dBFS
	DuckRatio     = 6
	DuckAttackMS  = 20
	DuckReleaseMS = 400
)

// Tail is the filters that sum the labelled streams into [out], seconds long. music are ducked while speech sounds;
// others are summed as they are. Without music or without speech it is one plain amix.
func Tail(others, speech, music []string, seconds string) string {
	bus := func(labels []string) string {
		return fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0,apad=whole_dur=%s,atrim=end=%s",
			strings.Join(labels, ""), len(labels), seconds, seconds)
	}
	if len(speech) == 0 || len(music) == 0 {
		all := append(append(append([]string(nil), others...), speech...), music...)
		return bus(all) + "[out]"
	}
	duck := fmt.Sprintf("[bed][key]sidechaincompress=threshold=%g:ratio=%d:attack=%d:release=%d[ducked]",
		DuckThreshold, DuckRatio, DuckAttackMS, DuckReleaseMS)
	all := append(append([]string(nil), others...), "[say]", "[ducked]")
	return strings.Join([]string{bus(speech) + ",asplit=2[say][key]", bus(music) + "[bed]", duck, bus(all) + "[out]"}, ";")
}
