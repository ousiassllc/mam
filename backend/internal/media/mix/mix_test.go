package mix_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/media/mix"
)

func TestTail_WithoutSpeechOrMusicIsThePlainMix(t *testing.T) {
	plain := "[m0][m1]amix=inputs=2:duration=longest:normalize=0,apad=whole_dur=6.000,atrim=end=6.000[out]"

	assert.Equal(t, plain, mix.Tail([]string{"[m0]"}, nil, []string{"[m1]"}, "6.000"), "music without speech is not ducked")
	assert.Equal(t, plain, mix.Tail([]string{"[m0]"}, []string{"[m1]"}, nil, "6.000"), "speech without music needs no ducking")
}

func TestTail_DucksOnlyTheMusicUnderTheSpeech(t *testing.T) {
	got := mix.Tail([]string{"[m0]"}, []string{"[m1]", "[m2]"}, []string{"[m3]"}, "6.000")

	assert.Equal(t, "[m1][m2]amix=inputs=2:duration=longest:normalize=0,apad=whole_dur=6.000,atrim=end=6.000,asplit=2[say][key];"+
		"[m3]amix=inputs=1:duration=longest:normalize=0,apad=whole_dur=6.000,atrim=end=6.000[bed];"+
		"[bed][key]sidechaincompress=threshold=0.02:ratio=6:attack=20:release=400[ducked];"+
		"[m0][say][ducked]amix=inputs=3:duration=longest:normalize=0,apad=whole_dur=6.000,atrim=end=6.000[out]", got)
}
