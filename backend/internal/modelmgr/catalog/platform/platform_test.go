package platform_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog/platform"
)

func blackwellOnly() *platform.Requires {
	return &platform.Requires{GPUArch: []string{platform.ArchBlackwell}, Reason: "FP4 の演算が要ります。", Source: "docs 2026-11-03"}
}

func noMac() *platform.Unsupported {
	return &platform.Unsupported{OS: []string{platform.OSDarwin}, Reason: "fp8 を MPS に載せられません。", Source: "issue 2026-11-03"}
}

// A PC inside the columns, a model without columns, and what is not known get no warning; only a host that is known to be outside does. An
// install is never refused, and the words say so.
func TestWarning(t *testing.T) {
	for name, tc := range map[string]struct {
		r    *platform.Requires
		u    *platform.Unsupported
		host platform.Host
		want []string // substrings of the warning; nil: none
	}{
		"no columns":                  {nil, nil, platform.Host{OS: "windows", GPUArch: platform.ArchAda}, nil},
		"Blackwell is inside":         {blackwellOnly(), nil, platform.Host{OS: "windows", GPUArch: platform.ArchBlackwell}, nil},
		"Ada is outside Blackwell":    {blackwellOnly(), nil, platform.Host{OS: "windows", GPUArch: platform.ArchAda}, []string{"NVIDIA Ada Lovelace", "対象: NVIDIA Blackwell", "FP4 の演算が要ります。", "導入はできます"}},
		"AMD is outside Blackwell":    {blackwellOnly(), nil, platform.Host{OS: "windows", GPUArch: platform.ArchAMD}, []string{"AMD Radeon", "対象外"}},
		"a Mac is outside Blackwell":  {blackwellOnly(), nil, platform.Host{OS: "darwin", GPUArch: platform.ArchApple}, []string{"Mac の GPU", "対象外"}},
		"unknown generation is quiet": {blackwellOnly(), nil, platform.Host{OS: "windows"}, nil},
		"no GPU is quiet":             {blackwellOnly(), nil, platform.Host{}, nil},
		"Windows is not unsupported":  {nil, noMac(), platform.Host{OS: "windows", GPUArch: platform.ArchAda}, nil},
		"macOS is unsupported":        {nil, noMac(), platform.Host{OS: "darwin"}, []string{"macOS", "動かない可能性が高い", "fp8 を MPS に載せられません。"}},
		"unknown OS is quiet":         {nil, noMac(), platform.Host{}, nil},
		"both say so":                 {blackwellOnly(), noMac(), platform.Host{OS: "darwin", GPUArch: platform.ArchApple}, []string{"macOS", "Mac の GPU"}},
		"OS requirement":              {&platform.Requires{OS: []string{platform.OSWindows}, Reason: "r", Source: "s 2026-11-03"}, nil, platform.Host{OS: "linux"}, []string{"Linux", "対象: Windows"}},
	} {
		got := platform.Warning(tc.r, tc.u, tc.host)
		if tc.want == nil {
			assert.Empty(t, got, name)
			continue
		}
		for _, w := range tc.want {
			assert.Contains(t, got, w, name)
		}
	}
}

// Validate wants known values, a reason and a source that says when it was read, and refuses a column that says nothing.
func TestValidate(t *testing.T) {
	assert.Empty(t, platform.Validate("m", blackwellOnly(), noMac()))
	assert.Empty(t, platform.Validate("m", nil, nil))

	has := func(errs []error, part string) bool {
		for _, e := range errs {
			if strings.Contains(e.Error(), part) {
				return true
			}
		}
		return false
	}
	errs := platform.Validate("m", &platform.Requires{GPUArch: []string{"blackwel"}, OS: []string{"os2", "os2"}}, &platform.Unsupported{})
	assert.True(t, has(errs, `"blackwel" is not a known value`), "%v", errs)
	assert.True(t, has(errs, `"os2" is not a known value`), "%v", errs)
	assert.True(t, has(errs, "the reason is required"), "%v", errs)
	assert.True(t, has(errs, "source must say"), "%v", errs)
	assert.True(t, has(errs, "unsupported names no os"), "%v", errs)
	assert.True(t, has(platform.Validate("m", &platform.Requires{Reason: "r", Source: "s 2026-11-03"}, nil), "neither gpu_arch nor os"))
	assert.True(t, has(platform.Validate("m", &platform.Requires{GPUArch: []string{"ada", "ada"}, Reason: "r", Source: "s 2026-11-03"}, nil), "listed twice"))
	assert.True(t, has(platform.Validate("m", nil, &platform.Unsupported{OS: []string{"darwin"}, Reason: "r", Source: "s 2026-13-45"}), "source must say"), "not a real date")
}

// The catalog's columns (Issue #979): NVFP4 LTX is Blackwell only (Lightricks' docs, ComfyUI's supports_nvfp4_compute), and the models that
// load umt5_xxl_fp8_e4m3fn_scaled (Wan 2.2) do not run on macOS: the reports of ComfyUI (#10292, #9255, #11626) name that file and the Wan 2.2
// templates, and no report names another model. The columns come with a reason and the date the source was read, and the models that have
// none (SDXL, the INT8 / bf16 LTX, and the other fp8 models: Flux, Qwen-Image, SD3.5, LTX-Video 2B, Chroma, HunyuanVideo) stay without:
// nothing is filled in that no primary source says, and a guess from another model's report is not a warning for this one.
func TestCatalogColumns(t *testing.T) {
	c := catalog.Default()
	nv, ok := c.Model("ltx-2.5-22b-distilled-nvfp4")
	require.True(t, ok)
	require.NotNil(t, nv.Requires)
	assert.Equal(t, []string{platform.ArchBlackwell}, nv.Requires.GPUArch)
	assert.Nil(t, nv.Unsupported)

	wan := 0
	for _, m := range c.Models {
		reported := false
		for _, f := range m.Files {
			reported = reported || f.Name == "umt5_xxl_fp8_e4m3fn_scaled.safetensors"
		}
		switch {
		case reported:
			wan++
			require.NotNil(t, m.Unsupported, "%s loads umt5_xxl_fp8_e4m3fn_scaled: ComfyUI #10292 reports it fails on a Mac (MPS)", m.ID)
			assert.Equal(t, []string{platform.OSDarwin}, m.Unsupported.OS, m.ID)
			assert.Contains(t, m.Unsupported.Source, "#10292", m.ID)
		case m.ID == "ltx-2.5-22b-distilled-nvfp4":
		case m.ID == "seedvr2-3b-fp8": // the fp8 file has F8_E4M3 tensors (read from the header of the pinned file, Issue #1031); the report is the same MPS fp8 one
			require.NotNil(t, m.Unsupported, m.ID)
			assert.Equal(t, []string{platform.OSDarwin}, m.Unsupported.OS, m.ID)
			assert.Contains(t, m.Unsupported.Source, "#10292", m.ID)
		case m.ID == "ltx-2.3-22b-distilled": // fp8 checkpoint and fp4 text encoder (Issue #1014); the report is the same MPS fp8 one, the F8 tensors are read from the file headers
			require.NotNil(t, m.Unsupported, m.ID)
			assert.Equal(t, []string{platform.OSDarwin}, m.Unsupported.OS, m.ID)
			assert.Contains(t, m.Unsupported.Source, "#10292", m.ID)
		case m.ID == "ltxv-13b-0.9.8-distilled": // the fp8 checkpoint has 480 F8_E4M3 tensors (read from the header of the pinned file, Issue #1014); the same MPS fp8 report
			require.NotNil(t, m.Unsupported, m.ID)
			assert.Equal(t, []string{platform.OSDarwin}, m.Unsupported.OS, m.ID)
			assert.Contains(t, m.Unsupported.Source, "#10292", m.ID)
		case m.ID == "krea2-turbo-int8": // the text encoder has F8_E4M3 tensors (read from the header of the pinned file); Issue #1289 asks for the column: the same MPS fp8 report
			require.NotNil(t, m.Unsupported, m.ID)
			assert.Equal(t, []string{platform.OSDarwin}, m.Unsupported.OS, m.ID)
			assert.Contains(t, m.Unsupported.Source, "#10292", m.ID)
		case m.ID == "wan22-s2v-14b": // the fp8 diffusion model has 468 F8_E4M3 tensors (read from the header of the pinned file, Issue #1153); the same MPS fp8 report (it also loads umt5_xxl_fp8_e4m3fn_scaled, so the first case already holds)
			require.NotNil(t, m.Unsupported, m.ID)
		default:
			assert.Nil(t, m.Unsupported, "%s: no report says it fails on a Mac", m.ID)
			assert.Nil(t, m.Requires, m.ID)
		}
	}
	assert.GreaterOrEqual(t, wan, 8, "the Wan 2.2 models of the catalog")
	for _, id := range []string{"sdxl-base", "ltx-2.5-22b-distilled", "noctq-v4-qwen-image21", "flux1-dev", "qwen-image", "sd35-medium", "ltx-video-2b"} {
		m, _ := c.Model(id)
		assert.Nil(t, m.Unsupported, id)
		assert.Nil(t, m.Requires, id)
	}
}

// catalog.Validate runs the check of the columns for every model: a column with an unknown value is a problem of the catalog.
func TestCatalogValidateChecksTheColumns(t *testing.T) {
	data, err := json.Marshal(catalog.Default())
	require.NoError(t, err)
	var c catalog.Catalog
	require.NoError(t, json.Unmarshal(data, &c))
	assert.Empty(t, catalog.Validate(&c, localcfg.TemplateByID))

	c.Models[0].Unsupported = &platform.Unsupported{OS: []string{"beos"}, Reason: "r", Source: "s 2026-11-03"}
	errs := catalog.Validate(&c, localcfg.TemplateByID)
	require.Len(t, errs, 1)
	assert.ErrorContains(t, errs[0], `model `+c.Models[0].ID+`: unsupported.os: "beos" is not a known value`)
}
