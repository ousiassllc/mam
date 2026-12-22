// The install of a catalog model whose file is on Civitai (Issue #1282), over the model manager's rig and the fake Civitai.
package civitaitest_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/fetch"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/civitai"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/civitaitest"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/mmtest"
)

func TestMain(m *testing.M) { mmtest.Main(m) }

const wrongToken = "civitaiwrongtoken987654321zyx"

// lockedBuffer is a log sink that the job workers write while the test reads.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newRig(t *testing.T, fake *civitaitest.Server, requiresToken bool, opts ...mmtest.Option) (*mmtest.Rig, *lockedBuffer) {
	t.Helper()
	logs := &lockedBuffer{}
	opts = append(opts, civitaitest.WithModel(fake, requiresToken), mmtest.WithLogger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	r := mmtest.New(t, opts...)
	r.InstallEngine()
	return r, logs
}

// install asks for the install with the acceptance of the license and returns the refusal message ("" when the job was made).
func install(t *testing.T, r *mmtest.Rig) (modelmanager.JobRef, string) {
	t.Helper()
	ref, err := r.Svc.InstallModel(context.Background(), civitaitest.ModelID, &civitaitest.License)
	if err == nil {
		return ref, ""
	}
	var invalid *modelmanager.InvalidError
	require.ErrorAs(t, err, &invalid, "a guidance, not a fault: %v", err)
	return ref, invalid.Message
}

func noJob(t *testing.T, r *mmtest.Rig) {
	t.Helper()
	m, err := r.Svc.Model(civitaitest.ModelID)
	require.NoError(t, err)
	assert.Empty(t, m.InstallJob, "no job")
	assert.NoFileExists(t, r.ModelFile(civitaitest.File))
}

// assertTokenOnlyOnCivitai checks that the token went to civitai.com alone, in the header, and never in a URL.
func assertTokenOnlyOnCivitai(t *testing.T, requests []civitaitest.Request, token string) {
	t.Helper()
	for _, q := range requests {
		assert.NotContains(t, q.Query, token, "never in the query: %s", q.Path)
		assert.NotContains(t, q.Query, "token=", "no ?token=: %s", q.Path)
		if q.Host == "civitai.com" {
			assert.Equal(t, "Bearer "+token, q.Auth)
		} else {
			assert.Empty(t, q.Auth, "no Authorization after the redirect to %s", q.Host)
		}
	}
}

func TestTheTokenGoesToCivitaiAloneAndTheFileIsVerified(t *testing.T) {
	for _, cdn := range []string{"b2.civitai.com", "civitai-delivery-worker-prod.5ac0637cfd0766c97916cefa3764fbdf.r2.cloudflarestorage.com"} {
		t.Run(cdn, func(t *testing.T) {
			fake := civitaitest.New(t)
			fake.CDN = cdn
			fake.LoginRequired.Store(true)
			r, logs := newRig(t, fake, true, mmtest.HFAuth())
			require.NoError(t, r.Svc.SetHuggingFaceToken("hf_mustnotreachcivitai"))
			require.NoError(t, r.Svc.Civitai.Set(civitaitest.Token))

			ref, msg := install(t, r)
			require.Empty(t, msg)
			st := r.Wait(ref.JobID)

			require.Equal(t, domain.JobSucceeded, st.State, st.Error)
			got, err := os.ReadFile(r.ModelFile(civitaitest.File))
			require.NoError(t, err)
			assert.Equal(t, civitaitest.File.Body, got)
			assert.Equal(t, []string{"civitai.com", cdn}, fake.Hosts())
			assertTokenOnlyOnCivitai(t, fake.Requests(), civitaitest.Token)
			assert.NotContains(t, logs.String(), civitaitest.Token)
		})
	}
}

func TestAModelThatRequiresTheTokenIsNotQueuedWithoutIt(t *testing.T) {
	fake := civitaitest.New(t)
	fake.LoginRequired.Store(true)
	r, _ := newRig(t, fake, true)

	_, err := r.Svc.InstallModel(context.Background(), civitaitest.ModelID, &civitaitest.License)

	var invalid *modelmanager.InvalidError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, civitai.NoToken, invalid.Message)
	assert.Contains(t, invalid.Message, "/model-manager/hf-external#mm-civitai")
	assert.Empty(t, fake.Requests(), "Civitai is not even asked")
	noJob(t, r)
}

// Civitai's refusals: the creator asks for a login on a file the catalog does not mark, a token it does not accept, early access.
func TestARefusalOfCivitaiMakesNoJobAndSaysWhy(t *testing.T) {
	cases := map[string]struct {
		token  string
		login  bool
		status int
		want   []string
	}{
		"login required, no token":     {login: true, want: []string{civitai.NoToken}},
		"token not accepted":           {token: wrongToken, login: true, want: []string{"HTTP 401", civitai.TokenSection}},
		"early access or paid":         {token: civitaitest.Token, status: 403, want: []string{"HTTP 403", "早期アクセス", "https://civitai.com/model-versions/3188234", civitai.TokenSection}},
		"the file is gone":             {status: 404, want: []string{"HTTP 404", "見つかりません"}},
		"the download limit of a user": {status: 429, want: []string{"上限"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fake := civitaitest.New(t)
			fake.LoginRequired.Store(tc.login)
			fake.Status.Store(int32(tc.status)) // #nosec G115 -- an HTTP status
			r, logs := newRig(t, fake, false)
			if tc.token != "" {
				require.NoError(t, r.Svc.Civitai.Set(tc.token))
			}

			_, msg := install(t, r)

			for _, want := range tc.want {
				assert.Contains(t, msg, want)
			}
			if tc.token != "" {
				assert.NotContains(t, msg, tc.token)
				assert.NotContains(t, logs.String(), tc.token)
			}
			assert.Equal(t, []string{"civitai.com"}, fake.Hosts(), "nothing was downloaded")
			noJob(t, r)
		})
	}
}

func TestARedirectToAnotherHostIsRefused(t *testing.T) {
	fake := civitaitest.New(t)
	fake.CDN = "attacker.r2.cloudflarestorage.com"
	r, _ := newRig(t, fake, false)
	require.NoError(t, r.Svc.Civitai.Set(civitaitest.Token))

	_, msg := install(t, r)

	assert.Contains(t, msg, "is not a download host")
	assert.NotContains(t, msg, civitaitest.Token)
	assert.Equal(t, []string{"civitai.com"}, fake.Hosts(), "the other host is never asked")
	noJob(t, r)
}

func TestAPublicFileNeedsNoTokenAndTheConsentIsStillAsked(t *testing.T) {
	fake := civitaitest.New(t)
	r, _ := newRig(t, fake, false)

	_, err := r.Svc.InstallModel(context.Background(), civitaitest.ModelID, nil)
	require.ErrorIs(t, err, modelmanager.ErrConsentRequired)
	assert.Empty(t, fake.Requests())

	ref, msg := install(t, r)
	require.Empty(t, msg)
	st := r.Wait(ref.JobID)
	require.Equal(t, domain.JobSucceeded, st.State, st.Error)
	for _, q := range fake.Requests() {
		assert.Empty(t, q.Auth)
	}
}

func TestAFileWithAnotherSHA256IsRefused(t *testing.T) {
	fake := civitaitest.New(t)
	fake.Body = bytes.Repeat([]byte("X"), len(civitaitest.File.Body))
	r, logs := newRig(t, fake, false)
	require.NoError(t, r.Svc.Civitai.Set(civitaitest.Token))

	ref, msg := install(t, r)
	require.Empty(t, msg)
	st := r.Wait(ref.JobID)

	require.Equal(t, domain.JobFailed, st.State)
	assert.Contains(t, st.Error, "SHA-256")
	assert.NotContains(t, st.Error, civitaitest.Token)
	assert.NotContains(t, logs.String(), civitaitest.Token)
	assert.NoFileExists(t, r.ModelFile(civitaitest.File))
	assert.NoFileExists(t, fetch.PartPath(r.ModelFile(civitaitest.File)))
}

func TestAnInterruptedDownloadFromCivitaiResumes(t *testing.T) {
	fake := civitaitest.New(t)
	r, _ := newRig(t, fake, false)
	require.NoError(t, r.Svc.Civitai.Set(civitaitest.Token))
	part := fetch.PartPath(r.ModelFile(civitaitest.File))
	require.NoError(t, os.MkdirAll(r.Layout.ModelPath("models/checkpoints"), 0o750))
	require.NoError(t, os.WriteFile(part, civitaitest.File.Body[:1000], 0o600))

	ref, msg := install(t, r)
	require.Empty(t, msg)
	st := r.Wait(ref.JobID)

	require.Equal(t, domain.JobSucceeded, st.State, st.Error)
	got, err := os.ReadFile(r.ModelFile(civitaitest.File))
	require.NoError(t, err)
	assert.Equal(t, civitaitest.File.Body, got)
	var resumed []string
	for _, q := range fake.Requests() {
		if q.Range == "bytes=1000-" {
			resumed = append(resumed, q.Host)
		}
	}
	assert.Equal(t, []string{"civitai.com", "b2.civitai.com"}, resumed, "the rest is asked for, through the redirect")
	assertTokenOnlyOnCivitai(t, fake.Requests(), civitaitest.Token)
}

func TestADownloadRefusedAfterTheCheckFailsTheJobWithTheSameGuidance(t *testing.T) {
	fake := civitaitest.New(t)
	fake.DenyDownload.Store(true)
	r, logs := newRig(t, fake, false)
	require.NoError(t, r.Svc.Civitai.Set(civitaitest.Token))

	ref, msg := install(t, r)
	require.Empty(t, msg)
	st := r.Wait(ref.JobID)

	require.Equal(t, domain.JobFailed, st.State)
	assert.Contains(t, st.Error, "HTTP 401")
	assert.Contains(t, st.Error, civitai.TokenSection)
	assert.NotContains(t, st.Error, civitaitest.Token)
	assert.NotContains(t, logs.String(), civitaitest.Token)
}

func TestTheTokenIsSavedReplacedAndRemovedAndOnlyItsEndIsTold(t *testing.T) {
	r := mmtest.New(t)

	require.NoError(t, r.Svc.Civitai.Set("  "+civitaitest.Token+"  "))
	ok, last, err := r.Svc.Civitai.Status()
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, civitaitest.Token[len(civitaitest.Token)-4:], last)

	require.NoError(t, r.Svc.Civitai.Set(wrongToken))
	_, last, err = r.Svc.Civitai.Status()
	require.NoError(t, err)
	assert.Equal(t, wrongToken[len(wrongToken)-4:], last, "replaced")

	var invalid *modelmanager.InvalidError
	require.ErrorAs(t, r.Svc.Civitai.Set("two words"), &invalid)

	require.NoError(t, r.Svc.Civitai.Clear())
	require.NoError(t, r.Svc.Civitai.Clear(), "removing a missing one is not an error")
	ok, last, err = r.Svc.Civitai.Status()
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, last)
	assert.NoFileExists(t, r.Layout.StatePath(), "the token is not written to a file")
}

// A required file that is already in place is not downloaded, so Civitai is not asked about it: a token removed since, or a
// Civitai that is down, does not stand in the way of fetching what is missing.
func TestAFileThatIsAlreadyInPlaceIsNotAskedAbout(t *testing.T) {
	fake := civitaitest.New(t)
	fake.WithExtra = true
	r, _ := newRig(t, fake, false)
	ref, msg := install(t, r)
	require.Empty(t, msg)
	require.Equal(t, domain.JobSucceeded, r.Wait(ref.JobID).State)
	require.NoError(t, os.Remove(r.ModelFile(civitaitest.Extra)))
	asked := len(fake.Requests())
	fake.Status.Store(503)

	ref, msg = install(t, r)

	require.Empty(t, msg, "not refused for the file it has")
	r.Wait(ref.JobID)
	for _, q := range fake.Requests()[asked:] {
		assert.NotEqual(t, "/api/download/models/3188234", q.Path)
	}
}

// An optional file that Civitai gives to signed-in users only is left out, and the job says what to do about it.
func TestAnOptionalFileThatNeedsALoginSaysSo(t *testing.T) {
	fake := civitaitest.New(t)
	fake.WithExtra = true
	fake.ExtraNeedsLogin.Store(true)
	r, _ := newRig(t, fake, false)

	ref, msg := install(t, r)
	require.Empty(t, msg)
	st := r.Wait(ref.JobID)

	require.Equal(t, domain.JobSucceeded, st.State, st.Error)
	assert.Contains(t, st.Progress.Message, civitaitest.Extra.Name)
	assert.Contains(t, st.Progress.Message, civitai.NoToken)
}
