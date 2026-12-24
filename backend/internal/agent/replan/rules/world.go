package rules

import (
	"bytes"
	"encoding/json"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
)

// worldPart is how one object of the Shot Spec shows a World State entity: the member that names it ("" for
// the singleton Camera) and, by LOCKable attribute, the members that show it (all of them for "").
type worldPart struct {
	field  replan.Field
	target domain.WorldTarget
	id     string
	locks  map[string]string
}

var worldParts = []worldPart{
	{"spec.character", domain.TargetCharacter, "id", map[string]string{domain.LockParamIdentity: "identity", "wardrobe": "wardrobe", "hairstyle": "hair"}},
	{"spec.product", domain.TargetProduct, "id", map[string]string{domain.LockParamGeometry: "geometry", domain.LockParamLabel: "label", "orientation": "orientation"}},
	{"spec.location", domain.TargetLocation, "id", map[string]string{"time": "time", "weather": "weather", domain.LockFieldLayoutReference: "id"}},
	{"spec.lighting", domain.TargetLocation, "", map[string]string{"lighting_state": ""}},
	{"spec.camera", domain.TargetCamera, "", map[string]string{"lens": "lens", "movement": "movement"}},
}

// keepsWorldLocks reports whether the edit of a Shot Spec object leaves every LOCKed attribute of the World State
// as it is, of the entity the Shot names now and of the one the edit names. An entity with a LOCK is not swapped out.
func (t Target) keepsWorldLocks(e replan.Edit) bool {
	for _, p := range worldParts {
		if p.field != e.Field {
			continue
		}
		var from, to map[string]json.RawMessage
		_ = json.Unmarshal(e.From, &from)
		if json.Unmarshal(e.To, &to) != nil {
			return false // not an object: it would drop whatever is locked
		}
		before, after := t.entity(p, from), t.entity(p, to)
		for attr, member := range p.locks {
			for _, id := range []string{before, after} {
				if !t.WorldLocks.Locked(p.target, id, attr) {
					continue
				}
				if before != after || (member == "" && !sameJSON(e.From, e.To)) || (member != "" && !bytes.Equal(from[member], to[member]) && !sameJSON(from[member], to[member])) {
					return false
				}
			}
		}
	}
	return true
}

// entity is the World State ID of what the spec object shows: the one it names, or the Shot's Location for the lighting.
func (t Target) entity(p worldPart, object map[string]json.RawMessage) string {
	var ref string
	switch {
	case p.target.IsSingleton():
		return ""
	case p.id == "": // the lighting is that of the Location of the Shot
		var spec struct {
			Location domain.SpecLocation `json:"location"`
		}
		_ = json.Unmarshal(t.Shot.ShotSpec, &spec)
		ref = spec.Location.ID
	default:
		_ = json.Unmarshal(object[p.id], &ref)
	}
	switch p.target {
	case domain.TargetCharacter:
		if c, ok := t.World.Character(ref); ok {
			return c.ID
		}
	case domain.TargetProduct:
		if x, ok := t.World.Product(ref); ok {
			return x.ID
		}
	case domain.TargetLocation:
		if l, ok := t.World.Location(ref); ok {
			return l.ID
		}
	}
	return ref
}
