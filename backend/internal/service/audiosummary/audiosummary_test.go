package audiosummary_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/audiosummary"
)

func TestAudioSummary_SkippedLayersAreListedAlsoWhenThereIsNoMix(t *testing.T) {
	skipped := []domain.SkippedAudio{
		{Layer: domain.LayerBGM, Prompt: "静かな曲", Reason: domain.SkipError, Detail: "API キーがありません"},
		{Layer: domain.LayerSE, Reason: domain.SkipPolicy},
	}
	for name, mix := range map[string]string{"no mix": "", "with mix": "audio/mix.wav"} {
		got := audiosummary.Of(domain.AudioTimeline{MixPath: mix, Skipped: skipped}, false)
		assert.Contains(t, got, "作れなかった音", name)
		assert.Contains(t, got, "BGM「静かな曲」（生成に失敗: API キーがありません）", name)
		assert.NotContains(t, got, "SE", name, "a layer the Quality Policy chose not to pay for is not a failure")
	}
	assert.NotContains(t, audiosummary.Of(domain.AudioTimeline{}, false), "作れなかった音")
}
