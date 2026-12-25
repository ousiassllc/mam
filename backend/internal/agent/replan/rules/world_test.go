package rules_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/replan/rules"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
)

func TestTarget_ApplyKeepsLockedWorldStateAttributes(t *testing.T) {
	spec := `{"shot_objective":"x","duration":"4.0s","camera":{"framing":"medium","lens":"35mm"},"lighting":{"mood":"warm"},"continuity":{},
		"character":{"id":"Aoi","identity":"locked","wardrobe":"red","hair":"long"},"location":{"id":"l1","time":"night"}}`
	tg := rules.Target{
		Shot: domain.Shot{ID: "s", Duration: 4, ShotSpec: json.RawMessage(spec)},
		World: domain.WorldContext{
			Characters: []domain.WorldCharacter{{ID: "c1", Name: "Aoi"}, {ID: "c2", Name: "Ren"}},
			Locations:  []domain.WorldLocation{{ID: "l1", Name: "Cafe"}},
		},
		WorldLocks: domain.LockSet{
			{Target: domain.TargetCharacter, ID: "c1", Field: "identity"}:      {},
			{Target: domain.TargetLocation, ID: "l1", Field: "time"}:           {},
			{Target: domain.TargetCamera, Field: "lens"}:                       {},
			{Target: domain.TargetLocation, ID: "l1", Field: "lighting_state"}: {},
		},
	}
	for name, tc := range map[string]struct {
		field   replan.Field
		to      string
		applied bool
	}{
		"another attribute":       {"spec.character", `{"id":"c1","identity":"locked","wardrobe":"blue","hair":"long"}`, true},
		"identity dropped":        {"spec.character", `{"id":"Aoi","wardrobe":"red","hair":"long"}`, false},
		"locked entity swapped":   {"spec.character", `{"id":"c2","identity":"locked","wardrobe":"red","hair":"long"}`, false},
		"the object removed":      {"spec.character", `null`, false},
		"locked time":             {"spec.location", `{"id":"l1","time":"noon"}`, false},
		"locked lighting":         {"spec.lighting", `{"mood":"cold"}`, false},
		"locked lens":             {"spec.camera", `{"framing":"medium","lens":"85mm"}`, false},
		"the lens stays the same": {"spec.camera", `{"framing":"wide","lens":"35mm"}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			res := tg.Apply([]replan.Edit{edit(t, tg, tc.field, tc.to)}, domain.BrandConstraints{})
			assert.Equal(t, tc.applied, len(res.Applied) == 1)
		})
	}
}
