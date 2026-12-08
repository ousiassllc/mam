package oauth_test

import (
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/chatgpt/oauth"
)

// tokenOf returns the value of name (--bone, --ink) in the block of tokens.css that opens with opener.
func tokenOf(t *testing.T, opener, name string) string {
	t.Helper()
	raw, err := os.ReadFile("../../../../static/src/css/tokens.css")
	require.NoError(t, err)
	dark, err := os.ReadFile("../../../../static/src/css/tokens-dark.css")
	require.NoError(t, err)
	css := string(raw) + string(dark)
	start := strings.Index(css, opener)
	require.GreaterOrEqual(t, start, 0, "tokens.css has %q", opener)
	block := css[start:]
	block = block[:strings.Index(block, "}")]
	m := regexp.MustCompile(name + `:\s*(#[0-9a-fA-F]{6});`).FindStringSubmatch(block)
	require.NotNil(t, m, "%q has %s", opener, name)
	return strings.ToLower(m[1])
}

func bodyOf(t *testing.T, url string) (int, string) {
	t.Helper()
	res := get(t, url)
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, string(b)
}

// The page the browser lands on after the sign-in is the guide's (C5, #1263; T1, T2, #1267): the --bone and --ink of Light, and of Dark under a dark OS, from
// tokens.css; Sora + Noto Sans JP as --font-sans says; headings SemiBold.
func TestCallback_PagesTakeTheTokensOfBothThemesAndTheGuidesType(t *testing.T) {
	lightBone, lightInk := tokenOf(t, `:root {`, "--bone"), tokenOf(t, `:root {`, "--ink")
	darkBone, darkInk := tokenOf(t, `:root[data-theme="dark"] {`, "--bone"), tokenOf(t, `:root[data-theme="dark"] {`, "--ink")
	tokens, err := os.ReadFile("../../../../static/src/css/tokens.css")
	require.NoError(t, err)
	fontSans := regexp.MustCompile(`--font-sans:\s*([^;]+);`).FindStringSubmatch(string(tokens))
	require.NotNil(t, fontSans, "tokens.css has --font-sans")

	listen := func(state string) (string, func()) {
		cb, err := oauth.Listen([]int{0}, state)
		require.NoError(t, err)
		return "http://127.0.0.1:" + strconv.Itoa(cb.Port()) + "/auth/callback", cb.Close
	}
	same, closeSame := listen("right")
	defer closeSame()
	denied, closeDenied := listen("right")
	defer closeDenied()

	// In order: the first request with the right state ends the attempt, so the next one finds it over.
	for _, c := range []struct {
		name   string
		url    string
		status int
	}{
		{"wrong state", same + "?code=evil&state=wrong", http.StatusBadRequest},
		{"signed in", same + "?code=abc&state=right", http.StatusOK},
		{"already ended", same + "?code=again&state=right", http.StatusConflict},
		{"refused", denied + "?error=access_denied&state=right", http.StatusOK},
	} {
		status, body := bodyOf(t, c.url)
		assert.Equal(t, c.status, status, c.name)
		assert.Contains(t, body, `<meta name="color-scheme" content="light dark">`, c.name)
		assert.Contains(t, body, "body{margin:3em;background:"+lightBone+";color:"+lightInk+";font-family:"+strings.ReplaceAll(fontSans[1], ", ", ",")+"}", c.name)
		assert.Contains(t, body, "h1{font-weight:600}", c.name)
		assert.Contains(t, body, "@media (prefers-color-scheme:dark){body{background:"+darkBone+";color:"+darkInk+"}}", c.name)
		assert.NotContains(t, body, "sans-serif;margin", c.name, "the type is in the style, not a style attribute of the browser's default")
	}
}
