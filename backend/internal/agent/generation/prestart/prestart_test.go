package prestart_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/generation/prestart"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

type chat struct{ messages []string }

func (c *chat) Announce(_ context.Context, _ string, m domain.ChatMessage) error {
	c.messages = append(c.messages, m.Content)
	return nil
}

func TestWarn_TellsThatAShotLongerThanTheModelIsCutShort(t *testing.T) {
	c := &chat{}
	w := prestart.Warner{Chat: c, Free: func(string) (uint64, error) { return 1 << 40, nil }, Logger: slog.New(slog.DiscardHandler)}
	run := prestart.Run{Takes: 1, ClipSeconds: 5, Model: "wan22-i2v-14b", Caps: modeladapter.VideoCapabilities{Durations: []float64{3, 4, 5}}}

	w.Warn(context.Background(), repository.ShotRef{Shot: domain.Shot{Duration: 5}}, run)
	assert.Empty(t, c.messages)

	w.Warn(context.Background(), repository.ShotRef{Shot: domain.Shot{OrderIndex: 1, Duration: 7}}, run)
	require.Len(t, c.messages, 1)
	assert.Contains(t, c.messages[0], "Shot 2 の企画尺 7.0 秒")
	assert.Contains(t, c.messages[0], "最長 5.0 秒")
}
