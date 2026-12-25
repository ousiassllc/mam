package service_test

import (
	"fmt"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/service"
)

// The Audio Director's planner runs on the Reasoning LLM: its open circuit breaker is a 502 with a
// reason, like its timeout, not an "audio mixing failed" with the internal error text.
func TestAudioError_AnOpenLLMCircuitBreakerIsAnAIErrorWithItsReason(t *testing.T) {
	err := service.AudioError(fmt.Errorf("plan: %w", llm.ErrCircuitOpen))

	var ai *service.AIError
	require.ErrorAs(t, err, &ai)
	assert.Contains(t, ai.Reason, "一時的に利用できません")
	assert.NotContains(t, ai.Reason, "ミキシング")
}

// A voice relay's unusable 2xx answer (no audio, too large, undecodable) is the vendor's failure, not a failed ffmpeg mix.
func TestAudioError_AnUnusableAnswerOfAVoiceRelayIsTheVendorsFailure(t *testing.T) {
	vendor := &modeladapter.ProviderError{Vendor: "fal", Status: 200, Message: "the answer has no audio"}

	var ai *service.AIError
	require.ErrorAs(t, service.AudioError(fmt.Errorf("speak: %w", modeladapter.AfterSubmit(vendor))), &ai)

	assert.Contains(t, ai.Reason, "使える答えを返しませんでした")
	assert.NotContains(t, ai.Reason, "ミキシング")
}

// The failures of the voice vendor and of the machine are the common error (#1010): the user reads the cause and the remedy, not what the vendor said.
func TestAudioError_TellsTheCauseAndTheRemedyOfAKnownFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want []string
	}{
		"no ElevenLabs key": {fmt.Errorf("speak: %w", audiodirector.ErrNoAPIKey), []string{"ElevenLabs の API キーが設定されていません", "API キーとログイン"}},
		"rate limit":        {&audiodirector.ProviderError{Status: 429, Message: "too many"}, []string{"レート制限", "しばらく待って"}},
		"vendor down":       {&audiodirector.ProviderError{Status: 503, Message: "<html>oops</html>"}, []string{"障害が起きています"}},
		"disk full":         {fmt.Errorf("mix: %w", syscall.ENOSPC), []string{"ディスクの空き容量が足りません", "空きを作って"}},
	} {
		t.Run(name, func(t *testing.T) {
			var ai *service.AIError
			require.ErrorAs(t, service.AudioError(tc.err), &ai)
			for _, w := range tc.want {
				assert.Contains(t, ai.Reason, w)
			}
			assert.NotContains(t, ai.Reason, "<html>", "what the vendor said is not in the reason")
		})
	}
}
