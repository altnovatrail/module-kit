package module

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/yaml"
)

// areasFile is format/areas.yaml of spec.Format at the tag go.mod requires, byte for byte
// (TestAreasAreSpecs): the fallback area of each subject that a package's skill_areas fills in is
// that of the format version the library reads, and embedding the one file keeps the rest of
// spec.Format out of every binary that imports the package.
//
//go:embed areas.yaml
var areasFile []byte

var areas = sync.OnceValue(func() formatv0.Areas { return mustLoadAreas(areasFile) })

// mustLoadAreas reads areas.yaml. A file that does not read is a fault in module-kit, since the copy
// is spec's, and mustLoadAreas panics on it, as regexp.MustCompile does.
func mustLoadAreas(data []byte) formatv0.Areas {
	a, err := loadAreas(data)
	if err != nil {
		panic(err)
	}
	return a
}

// loadAreas reads a file of areas.yaml as the format has a reader do it: by the YAML rules, against
// its schema, areas.schema.json, and only then into its type of formatv0, strictly.
func loadAreas(data []byte) (formatv0.Areas, error) {
	value, err := yaml.Read(data)
	if err != nil {
		return formatv0.Areas{}, fmt.Errorf("module: areas.yaml: %w", err)
	}
	if errs := schema.Validate("areas.schema.json", value); len(errs) > 0 {
		texts := make([]string, len(errs))
		for i, e := range errs {
			texts[i] = e.String()
		}
		return formatv0.Areas{}, fmt.Errorf("module: areas.yaml is refused by areas.schema.json: %s", strings.Join(texts, "; "))
	}
	return schema.Decode[formatv0.Areas](value)
}

// FallbackArea gives the fallback area of a subject, as areas.yaml of the format version the library
// reads gives it: the area of each skill of a module of that subject that names none of its own.
// It is false for a subject that the file does not name.
func FallbackArea(subject formatv0.Subject) (formatv0.Area, bool) {
	area, ok := areas().Subjects[subject]
	return area, ok
}

// SkillAreas gives the area of each skill of a skill graph, by its local ID, in a module of the
// subject: the skill's own area, or else the fallback area of the subject. The package holds them in
// its canonical view, as skill_areas, and a reader takes a skill's area from there. The error is for
// a subject that areas.yaml does not name, which no manifest that passed its schema has.
func SkillAreas(g formatv0.SkillGraph, subject formatv0.Subject) (formatv0.SkillAreas, error) {
	fallback, ok := FallbackArea(subject)
	if !ok {
		return nil, fmt.Errorf("module: the subject %s has no fallback area in areas.yaml", subject)
	}
	found := make(formatv0.SkillAreas, len(g.Skills))
	for id, skill := range g.Skills {
		found[id] = fallback
		if skill.Area != nil {
			found[id] = *skill.Area
		}
	}
	return found, nil
}
