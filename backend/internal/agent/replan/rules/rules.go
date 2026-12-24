// Package rules decides which edits of a replan proposal the LOCKs allow and what a Shot looks like with
// them applied. The same rules make the proposal and apply it after the user approved it.
package rules

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
)

const (
	storyboardPrefix = "storyboard."
	specPrefix       = "spec."
)

// fields lists every Field with the parameters (spec/spec.md §6) that keep an edit of it out when they
// are MANUAL or LOCK. Prompt keeps out everything of the Shot.
var fields = []struct {
	name   replan.Field
	guards []domain.LockParameter
}{
	{replan.FieldSceneObjective, []domain.LockParameter{domain.ParamStory}},
	{replan.FieldObjective, []domain.LockParameter{domain.ParamStory, domain.ParamPrompt}},
	{replan.FieldDuration, []domain.LockParameter{domain.ParamEditing, domain.ParamPrompt}},
	{"storyboard.description", []domain.LockParameter{domain.ParamStory, domain.ParamPrompt}},
	{"storyboard.action", []domain.LockParameter{domain.ParamStory, domain.ParamActing, domain.ParamPrompt}},
	{"storyboard.dialogue", []domain.LockParameter{domain.ParamStory, domain.ParamDialogue, domain.ParamPrompt}},
	{"storyboard.framing", []domain.LockParameter{domain.ParamCamera, domain.ParamPrompt}},
	{"storyboard.camera", []domain.LockParameter{domain.ParamCamera, domain.ParamPrompt}},
	{"storyboard.composition", []domain.LockParameter{domain.ParamCamera, domain.ParamPrompt}},
	{"spec.shot_objective", []domain.LockParameter{domain.ParamStory, domain.ParamPrompt}},
	{"spec.character", []domain.LockParameter{domain.ParamCharacterIdentity, domain.ParamPrompt}},
	{"spec.product", []domain.LockParameter{domain.ParamProductGeometry, domain.ParamPrompt}},
	{"spec.location", []domain.LockParameter{domain.ParamPrompt}},
	{"spec.acting", []domain.LockParameter{domain.ParamActing, domain.ParamPrompt}},
	{"spec.camera", []domain.LockParameter{domain.ParamCamera, domain.ParamPrompt}},
	{"spec.lighting", []domain.LockParameter{domain.ParamLighting, domain.ParamPrompt}},
	{"spec.style", []domain.LockParameter{domain.ParamPrompt}},
}

// Fields lists the names of every Field.
func Fields() []replan.Field {
	out := make([]replan.Field, len(fields))
	for i, f := range fields {
		out[i] = f.name
	}
	return out
}

// Target is a following Shot as it is now, with the LOCKs on it.
type Target struct {
	Shot           domain.Shot
	SceneObjective string
	// Locks holds the settings of the Shot and ProjectLocks those of the Project (Story).
	Locks, ProjectLocks domain.ParameterLocks
	// World and WorldLocks keep the LOCKed attributes of the World State out of the Shot Spec.
	World      domain.WorldContext
	WorldLocks domain.LockSet
}

// Allowed reports whether the LOCKs let a proposal change the field of the Shot.
func (t Target) Allowed(f replan.Field) bool {
	i := slices.IndexFunc(fields, func(d struct {
		name   replan.Field
		guards []domain.LockParameter
	}) bool {
		return d.name == f
	})
	if i < 0 {
		return false
	}
	return !slices.ContainsFunc(fields[i].guards, func(p domain.LockParameter) bool {
		return t.Locks.Mode(p).KeepsTheAgentsOut() || t.ProjectLocks.Mode(p).KeepsTheAgentsOut()
	})
}

// Current is the value of the field now; false when the Shot does not have it (no storyboard, no spec).
func (t Target) Current(f replan.Field) (json.RawMessage, bool) {
	var v any
	switch {
	case f == replan.FieldSceneObjective:
		v = t.SceneObjective
	case f == replan.FieldObjective:
		v = t.Shot.Objective
	case f == replan.FieldDuration:
		v = t.Shot.Duration
	case strings.HasPrefix(string(f), storyboardPrefix):
		return member(t.Shot.ShotSpec, "storyboard", strings.TrimPrefix(string(f), storyboardPrefix))
	default:
		if _, ok := t.Shot.CanonicalSpec(); !ok {
			return nil, false
		}
		return member(t.Shot.ShotSpec, "", strings.TrimPrefix(string(f), specPrefix))
	}
	raw, err := json.Marshal(v)
	return raw, err == nil
}

// member reads key of the JSON object doc, or of the object under group. A missing key is null.
func member(doc json.RawMessage, group, key string) (json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		return nil, false
	}
	if group != "" {
		raw, ok := m[group]
		if !ok {
			return nil, false
		}
		return member(raw, "", key)
	}
	if v, ok := m[key]; ok {
		return v, true
	}
	return json.RawMessage("null"), true
}

// Apply applies the edits of this Shot. An edit is left out when the LOCKs keep it out, when the field
// no longer has the value the proposal was made from, or when the value cannot be used. When the Shot
// Spec the edits give is not usable for the length of the Shot, or breaks a LOCK constraint of brand,
// nothing of the Shot changes (the Scene objective aside).
func (t Target) Apply(edits []replan.Edit, brand domain.BrandConstraints) replan.Result {
	res := t.result()
	doc := map[string]json.RawMessage{}
	if len(t.Shot.ShotSpec) > 0 {
		if err := json.Unmarshal(t.Shot.ShotSpec, &doc); err != nil {
			res.Skipped = edits
			return res
		}
	}
	var frame map[string]json.RawMessage
	_ = json.Unmarshal(doc["storyboard"], &frame)
	var shotEdits []replan.Edit
	for _, e := range edits {
		cur, ok := t.Current(e.Field)
		if !ok || !t.Allowed(e.Field) || !t.keepsWorldLocks(e) || !sameJSON(cur, e.From) || sameJSON(e.From, e.To) || brand.CheckText(string(e.To)) != nil {
			res.Skipped = append(res.Skipped, e)
			continue
		}
		var text string
		isText := json.Unmarshal(e.To, &text) == nil
		switch {
		case e.Field == replan.FieldSceneObjective || e.Field == replan.FieldObjective:
			if !isText || strings.TrimSpace(text) == "" {
				res.Skipped = append(res.Skipped, e)
				continue
			}
			if e.Field == replan.FieldSceneObjective {
				res.SceneObjective = text
				res.Applied = append(res.Applied, e)
				continue
			}
			res.Objective = text
		case e.Field == replan.FieldDuration:
			var seconds float64
			if json.Unmarshal(e.To, &seconds) != nil || seconds <= 0 || seconds > domain.MaxShotSeconds {
				res.Skipped = append(res.Skipped, e)
				continue
			}
			res.Duration = seconds
		case strings.HasPrefix(string(e.Field), storyboardPrefix):
			if !isText {
				res.Skipped = append(res.Skipped, e)
				continue
			}
			frame[strings.TrimPrefix(string(e.Field), storyboardPrefix)] = e.To
		default:
			doc[strings.TrimPrefix(string(e.Field), specPrefix)] = e.To
		}
		shotEdits = append(shotEdits, e)
	}
	if len(shotEdits) == 0 {
		return res
	}
	spec, ok := t.encode(doc, frame, res.Duration)
	if !ok {
		res.Objective, res.Duration = t.Shot.Objective, t.Shot.Duration
		res.Skipped = append(res.Skipped, shotEdits...)
		return res
	}
	res.ShotSpec = spec
	res.Applied = append(res.Applied, shotEdits...)
	return res
}

func (t Target) result() replan.Result {
	return replan.Result{SceneObjective: t.SceneObjective, Objective: t.Shot.Objective, Duration: t.Shot.Duration, ShotSpec: t.Shot.ShotSpec}
}

// encode writes the storyboard frame and the length back into the shot_spec and checks the Canonical
// Shot Spec when the Shot has one.
func (t Target) encode(doc, frame map[string]json.RawMessage, duration float64) (json.RawMessage, bool) {
	if frame != nil {
		raw, err := json.Marshal(frame)
		if err != nil {
			return nil, false
		}
		doc["storyboard"] = raw
	}
	_, hasSpec := t.Shot.CanonicalSpec()
	if hasSpec {
		doc["duration"], _ = json.Marshal(domain.FormatDuration(duration))
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, false
	}
	if hasSpec {
		spec, ok := domain.Shot{ShotSpec: raw}.CanonicalSpec()
		if !ok || spec.Validate(duration) != nil {
			return nil, false
		}
	}
	return raw, true
}

func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	p, errA := json.Marshal(x)
	q, errB := json.Marshal(y)
	return errA == nil && errB == nil && bytes.Equal(p, q)
}
