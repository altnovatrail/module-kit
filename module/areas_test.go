package module

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/altnovatrail/spec"
	"github.com/altnovatrail/spec/types/formatv0"
)

// The copy of areas.yaml is format/areas.yaml of spec.Format: the same file, byte for byte, of the
// format version the library reads.
func TestAreasAreSpecs(t *testing.T) {
	want, err := fs.ReadFile(spec.Format, "areas.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(areasFile, want) {
		t.Error("module/areas.yaml is not format/areas.yaml of spec.Format: copy it again from the module cache")
	}
}

// Every subject of common.schema.json has its fallback area, so that every skill of a module that
// passed its schema has an area.
func TestEverySubjectHasAFallback(t *testing.T) {
	data, err := fs.ReadFile(spec.Format, "schemas/common.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var common struct {
		Defs struct {
			Subject struct{ Enum []formatv0.Subject } `json:"subject"`
			Area    struct{ Enum []formatv0.Area }    `json:"area"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &common); err != nil {
		t.Fatal(err)
	}
	if len(common.Defs.Subject.Enum) == 0 {
		t.Fatal("common.schema.json lists no subject")
	}
	for _, subject := range common.Defs.Subject.Enum {
		area, ok := FallbackArea(subject)
		if !ok {
			t.Errorf("the subject %s has no fallback area", subject)
		}
		if _, known := areas().Areas[area]; ok && !known {
			t.Errorf("the fallback area %s of %s is no area of areas.yaml", area, subject)
		}
	}
	if got := len(areas().Areas); got != len(common.Defs.Area.Enum) {
		t.Errorf("areas.yaml names %d areas, and common.schema.json %d", got, len(common.Defs.Area.Enum))
	}
}

// A skill stands in its own area, or else in the fallback area of its module's subject; a subject
// that areas.yaml does not name gives an error, as no manifest that passed its schema does.
func TestSkillAreas(t *testing.T) {
	logic := formatv0.AreaLogic
	g := formatv0.SkillGraph{Skills: map[formatv0.SkillID]formatv0.Skill{
		"counting": {}, "patterns": {Area: &logic},
	}}
	got, err := SkillAreas(g, "mathematics")
	if err != nil {
		t.Fatal(err)
	}
	if want := (formatv0.SkillAreas{"counting": formatv0.AreaNumbers, "patterns": formatv0.AreaLogic}); !maps.Equal(got, want) {
		t.Errorf("the areas are %v; want %v", got, want)
	}
	if got, err := SkillAreas(formatv0.SkillGraph{}, "writing"); err != nil || len(got) != 0 {
		t.Errorf("a graph with no skills gives %v, %v", got, err)
	}
	if _, err := SkillAreas(g, "chess"); err == nil || !strings.Contains(err.Error(), "chess") {
		t.Errorf("a subject with no fallback area gives %v", err)
	}
}

// A file of areas.yaml that the YAML rules or its schema refuse does not load, and the copy that
// does not load panics: a fault of module-kit.
func TestLoadAreas(t *testing.T) {
	for name, data := range map[string]string{
		"not YAML":           "areas: [\n",
		"refused by schema":  "areas: {}\n",
		"an unknown subject": strings.Replace(string(areasFile), "mathematics: numbers", "chess: logic", 1),
	} {
		if _, err := loadAreas([]byte(data)); err == nil {
			t.Errorf("%s: loads", name)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a copy that does not load does not panic")
		}
	}()
	mustLoadAreas([]byte("areas: {}\n"))
}
