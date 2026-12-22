package catalog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog/choice"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog/launchargs"
)

// hfRepoURL matches the Hugging Face repository a pinned file URL lies in.
var hfRepoURL = regexp.MustCompile(`^(https://huggingface\.co/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/resolve/`)

// githubAssetURL matches a pinned file of a GitHub repository: a release asset (the tag is a name, so the SHA-256 is the pin), a file at
// a 40-digit commit (raw.githubusercontent.com) or the same through github.com/<repo>/raw/<commit>/ (the form that follows a Git LFS file to its content: raw.githubusercontent.com
// answers an LFS file with its pointer, the opencv_zoo ONNX files are such). The first group is the repository's page; the raw form names it without the host.
var githubAssetURL = regexp.MustCompile(`^(https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/(?:releases/download/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+|raw/[0-9a-f]{40}/[^?#\s]+)$|^https://raw\.githubusercontent\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/[0-9a-f]{40}/[^?#\s]+$`)

// inRepoOf reports whether the page at source is in the Hugging Face or GitHub repository the pinned file url lies in: then the file is
// the original, and a source note is not needed.
func inRepoOf(url, source string) bool {
	repo := ""
	if m := hfRepoURL.FindStringSubmatch(url); m != nil {
		repo = m[1]
	} else if m := githubAssetURL.FindStringSubmatch(url); m != nil {
		repo = m[1]
		if repo == "" {
			repo = "https://github.com/" + m[2]
		}
	}
	return repo != "" && (source == repo || strings.HasPrefix(source, repo+"/"))
}

func validateResourceSets(c *Catalog) []error {
	var errs []error
	seen := map[string]bool{}
	for _, s := range c.ResourceSets {
		where := "assets " + s.Runtime
		if seen[s.Runtime] {
			errs = append(errs, fmt.Errorf("%s: duplicate runtime", where))
		}
		seen[s.Runtime] = true
		errs = append(errs, validateResourceSet(where, s)...)
	}
	for _, r := range c.Runtimes {
		switch {
		case r.OwnModels && seen[r.ID]:
			errs = append(errs, fmt.Errorf("runtime %s: it fetches its own models, so it has no weights and dependencies (data/assets/%s.json)", r.ID, r.ID))
		case !r.OwnModels && !seen[r.ID]:
			errs = append(errs, fmt.Errorf("runtime %s: no weights and dependencies (data/assets/%s.json)", r.ID, r.ID))
		}
		set, _ := c.ResourceSet(r.ID)
		errs = append(errs, launchargs.Check("runtime "+r.ID, r.Launch.Args, set.Choices, set.modelAssets)...)
	}
	return errs
}

func validateResourceSet(where string, s ResourceSet) []error {
	var errs []error
	if !runtimeIDPattern.MatchString(s.Runtime) || len(s.Assets) == 0 || len(s.Licenses) == 0 {
		errs = append(errs, fmt.Errorf("%s: a runtime id (slug), licenses and assets are required", where))
	}
	licenses := map[string]bool{}
	for _, l := range s.Licenses {
		if licenses[l.ID] {
			errs = append(errs, fmt.Errorf("%s: license %q is listed twice", where, l.ID))
		}
		licenses[l.ID] = true
		errs = append(errs, validateResourceLicense(where, l)...)
	}
	names, dests, used := map[string]bool{}, map[string]string{}, map[string]bool{}
	required := false
	for _, a := range s.Assets {
		used[a.Choice] = true
		aw := where + " asset " + a.Name
		if names[a.Name] {
			errs = append(errs, fmt.Errorf("%s: listed twice", aw))
		}
		names[a.Name] = true
		required = required || a.Required
		if !licenses[a.License] {
			errs = append(errs, fmt.Errorf("%s: license %q is not one of the licenses of the set", aw, a.License))
		}
		errs = append(errs, validateResource(aw, a)...)
		for _, f := range a.Files() {
			if other, dup := dests[f.Dest]; dup {
				errs = append(errs, fmt.Errorf("%s: dest %s is also the dest of %s", aw, f.Dest, other))
			}
			dests[f.Dest] = a.Name
		}
	}
	if len(s.Assets) > 0 && !required {
		errs = append(errs, fmt.Errorf("%s: at least one asset must be required", where))
	}
	return append(errs, choice.Check(where, s.Choices, licenses, used)...)
}

func validateResourceLicense(where string, l ResourceLicense) []error {
	lw := where + " license " + l.ID
	var errs []error
	if l.ID == "" || l.Name == "" || strings.TrimSpace(l.Summary) == "" || !strings.HasPrefix(l.URL, "https://") {
		errs = append(errs, fmt.Errorf("%s: id, name, an https url and a summary are required", lw))
	}
	switch l.Commercial {
	case modellicense.Yes:
	case modellicense.Conditional, modellicense.No, modellicense.Unknown:
		if strings.TrimSpace(l.Notice) == "" {
			errs = append(errs, fmt.Errorf("%s: commercial %s needs a notice that says what to watch for", lw, l.Commercial))
		}
	default:
		errs = append(errs, fmt.Errorf("%s: commercial must be yes, conditional, no or unknown", lw))
	}
	return errs
}

func validateResource(aw string, a Resource) []error {
	var errs []error
	switch {
	case a.Name == "" || strings.TrimSpace(a.Description) == "":
		errs = append(errs, fmt.Errorf("%s: name and description are required", aw))
	case !modelURLPattern.MatchString(a.URL) && !githubAssetURL.MatchString(a.URL):
		errs = append(errs, fmt.Errorf("%s: url must be https://huggingface.co/<repo>/resolve/<40-hex commit>/<path>, a GitHub release asset or a raw.githubusercontent.com file at a 40-hex commit", aw))
	case !sha256Pattern.MatchString(a.SHA256):
		errs = append(errs, fmt.Errorf("%s: sha256 must be 64 lower-case hex digits", aw))
	case a.Size <= 0:
		errs = append(errs, fmt.Errorf("%s: size is required", aw))
	case a.Role != "" && (a.Role != launchargs.RoleModel || a.IsArchive()):
		errs = append(errs, fmt.Errorf("%s: role must be %q, on a file", aw, launchargs.RoleModel))
	}
	src := a.Source
	switch {
	case src.Name == "" || !strings.HasPrefix(src.URL, "https://"):
		errs = append(errs, fmt.Errorf("%s: source needs a name and an https url of the original", aw))
	case !inRepoOf(a.URL, src.URL) && !hasCheckDate(src.Note):
		errs = append(errs, fmt.Errorf("%s: the file is not downloaded from its source: source_note must say where the original is and the date (YYYY-MM-DD) its SHA-256 was checked", aw))
	}
	return append(errs, validateResourceFiles(aw, a)...)
}

func validateResourceFiles(aw string, a Resource) []error {
	var errs []error
	switch {
	case !a.IsArchive():
		if a.Format != "" || len(a.Members) > 0 {
			errs = append(errs, fmt.Errorf("%s: a file has no format and no members", aw))
		}
		if !relativeSlashPath(a.Dest) || strings.HasSuffix(a.Dest, "/") {
			errs = append(errs, fmt.Errorf("%s: dest %q must be a relative slash path of a file", aw, a.Dest))
		}
	case a.Format != FormatZip && a.Format != FormatTarGz:
		errs = append(errs, fmt.Errorf("%s: format must be zip or tar.gz for an archive (without a dest)", aw))
	case len(a.Members) == 0:
		errs = append(errs, fmt.Errorf("%s: an archive needs its members", aw))
	}
	entries := map[string]bool{}
	for _, m := range a.Members {
		switch {
		case m.Entry == "" || strings.HasPrefix(m.Entry, "/") || strings.Contains(m.Entry, `\`) || slices.Contains(strings.Split(m.Entry, "/"), ".."):
			errs = append(errs, fmt.Errorf("%s: member entry %q is not a plain archive path", aw, m.Entry))
		case !relativeSlashPath(m.Dest) || strings.HasSuffix(m.Dest, "/"):
			errs = append(errs, fmt.Errorf("%s: member dest %q must be a relative slash path of a file", aw, m.Dest))
		case m.Size <= 0 || !sha256Pattern.MatchString(m.SHA256):
			errs = append(errs, fmt.Errorf("%s: member %s needs a size and a 64-digit sha256", aw, m.Entry))
		case entries[m.Entry]:
			errs = append(errs, fmt.Errorf("%s: member %s is listed twice", aw, m.Entry))
		}
		entries[m.Entry] = true
	}
	return errs
}

// validateLogin checks what a model behind a login needs: its files stay where the login is asked for.
func validateLogin(where string, m Model) []error {
	var errs []error
	if m.RequiresCivitaiToken && !slices.ContainsFunc(m.Files, func(f File) bool { return civitaiURLPattern.MatchString(f.URL) }) {
		errs = append(errs, fmt.Errorf("%s: a model that requires the Civitai token has a file on civitai.com", where))
	}
	if m.RequiresHFToken {
		// The files of a login-only model stay at the Hugging Face repository that asks for the login: a mirror of a third
		// party would be a way round the gate (and the install checks the access against that repository).
		for _, f := range m.Files {
			if f.SourceNote != "" {
				errs = append(errs, fmt.Errorf("%s: file %s: a model behind a Hugging Face login is not mirrored by a third party", where, f.Name))
			}
		}
	}
	return errs
}
