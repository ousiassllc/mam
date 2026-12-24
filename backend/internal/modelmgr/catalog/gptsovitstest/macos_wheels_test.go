package gptsovitstest_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

const repoRoot = "../../../../.."

func repoFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, path))
	require.NoError(t, err)
	return data
}

// The macOS wheel workflow is started by hand only (it must never run on a push or a pull request), holds no write token
// and so cannot publish a Release by itself.
func TestMacOSWheelWorkflowIsManualAndReadOnly(t *testing.T) {
	var workflow struct {
		On          map[string]any    `yaml:"on"`
		Permissions map[string]string `yaml:"permissions"`
		Jobs        map[string]struct {
			Permissions map[string]string `yaml:"permissions"`
			Env         map[string]string `yaml:"env"`
		} `yaml:"jobs"`
	}
	require.NoError(t, yaml.Unmarshal(repoFile(t, ".github/workflows/gptsovits-macos-wheels.yml"), &workflow))

	require.Len(t, workflow.On, 1)
	assert.Contains(t, workflow.On, "workflow_dispatch")
	assert.Equal(t, map[string]string{"contents": "read"}, workflow.Permissions)
	require.NotEmpty(t, workflow.Jobs)
	for name, job := range workflow.Jobs {
		assert.Empty(t, job.Permissions, "job %s widens the permissions", name)
		assert.Regexp(t, `^[0-9a-f]{64}$`, job.Env["PYTHON_SHA256"], "job %s", name)
	}
}

// Every source the wheels are built from is the official sdist on PyPI at a fixed version with a real SHA-256: exactly the
// three parts GPT-SoVITS needs to start, no fork.
func TestMacOSWheelSourcesArePinned(t *testing.T) {
	var files []string
	for line := range strings.Lines(string(repoFile(t, "scripts/gptsovits-macos/sources.txt"))) {
		fields := strings.Fields(line)
		require.Len(t, fields, 2, "line %q", line)
		assert.Regexp(t, `^[0-9a-f]{64}$`, fields[0])
		assert.NotEqual(t, strings.Repeat("0", 64), fields[0])
		assert.True(t, strings.HasPrefix(fields[1], "https://files.pythonhosted.org/packages/"), fields[1])
		files = append(files, fields[1][strings.LastIndex(fields[1], "/")+1:])
	}
	slices.Sort(files)
	assert.Equal(t, []string{"jieba-0.42.1.tar.gz", "jieba_fast-0.53.tar.gz", "pyopenjtalk-0.4.1.tar.gz"}, files)
}

// The script runs on macOS, whose bsdtar applies a -C before it reads the names of -T (GNU tar: after them), so the names
// found under another directory are not there. Linux cannot show it by running, hence the check of the command.
func TestMacOSWheelBuildDoesNotMixTarFileListAndChdir(t *testing.T) {
	for line := range strings.Lines(string(repoFile(t, "scripts/gptsovits-macos/build.sh"))) {
		for command := range strings.SplitSeq(line, "|") {
			fields := strings.Fields(command)
			if len(fields) > 0 && fields[0] == "tar" && slices.Contains(fields, "-T") {
				assert.NotContains(t, fields, "-C", "line %q", line)
			}
		}
	}
}
