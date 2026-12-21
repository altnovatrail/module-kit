package modulepackage

import (
	"fmt"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/canonical"
	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/translation"
	"github.com/altnovatrail/module-kit/internal/yaml"
	"github.com/altnovatrail/module-kit/module"
)

// The members of the canonical view that the code names, and the field of the format version.
const (
	versionField       = "module_format_version"
	manifestMember     = "manifest"
	skillGraphMember   = "skill_graph"
	skillTiersMember   = "skill_tiers"
	skillAreasMember   = "skill_areas"
	tasksMember        = "tasks"
	instancesMember    = "instances"
	translationsMember = "translations"
)

// The member of the canonical view of each file of a part that a module has once, and of each
// folder of a part that it has many of.
var (
	onceParts = map[string]string{
		"manifest.yaml":      manifestMember,
		"skill-graph.yaml":   skillGraphMember,
		"traps.yaml":         "traps",
		"techniques.yaml":    "techniques",
		"classes.yaml":       "classes",
		"solving-steps.yaml": "solving_steps",
		"reading-list.yaml":  "reading_list",
		"memo.yaml":          "memo",
	}
	manyParts = map[string]string{"tasks/": tasksMember, "lessons/": "lessons"}
)

// canonicalView builds the canonical view of a module that passed its check: each part under its
// member, as the JSON value of its file is — but the scene vectors, evidence of the build that no
// reader of the package needs, which no member holds —, with an integer that the reader of YAML
// gave as a double as an integer; the file of each translation as it is, under its language of the
// member translations and the member of the part it translates; skill_tiers and skill_areas, when
// it has a skill graph; and instances, when a task is a template, with the results of its solver,
// as the check of the module counted them.
func canonicalView(fsys fs.FS, files []string, instances map[string][]formatv0.Numbers) (map[string]any, error) {
	view := map[string]any{}
	for _, file := range files {
		language, base := "", file
		if rest, ok := strings.CutPrefix(file, translation.Folder); ok {
			language, base, _ = strings.Cut(rest, "/")
		}
		member, id, ok := memberOf(base)
		if !ok {
			continue
		}
		at := view
		if language != "" {
			at = memberMap(memberMap(view, translationsMember), language)
		}
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, err
		}
		value, err := yaml.Read(data)
		if err != nil {
			return nil, fmt.Errorf("modulepackage: %s, which passed the check: %w", file, err)
		}
		value = integers(value)
		if id == "" {
			at[member] = value
			continue
		}
		memberMap(at, member)[id] = value
	}
	if value, ok := view[skillGraphMember]; ok {
		graph := decode[formatv0.SkillGraph](value)
		tiers, err := module.Tiers(graph)
		if err != nil {
			return nil, fmt.Errorf("modulepackage: the tiers of a skill graph that passed the check: %w", err)
		}
		view[skillTiersMember] = schema.ValueOf(tiers)
		manifest, _ := view[manifestMember].(map[string]any)
		subject, _ := manifest["subject"].(string)
		areas, err := module.SkillAreas(graph, formatv0.Subject(subject))
		if err != nil {
			return nil, fmt.Errorf("modulepackage: the areas of a skill graph that passed the check: %w", err)
		}
		view[skillAreasMember] = schema.ValueOf(areas)
	}
	if len(instances) > 0 {
		member := make(map[string]any, len(instances))
		for id, numbers := range instances {
			member[id] = schema.ValueOf(numbers)
		}
		view[instancesMember] = member
	}
	return view, nil
}

// memberOf gives the member of the canonical view that a file of a part stands under, with the local
// ID of its entry for a part that a module has many of, and false for a file of no part.
func memberOf(file string) (member, id string, ok bool) {
	if member, ok := onceParts[file]; ok {
		return member, "", true
	}
	folder, name := path.Split(file)
	if member, ok := manyParts[folder]; ok {
		return member, strings.TrimSuffix(name, ".yaml"), true
	}
	return "", "", false
}

// integers gives a JSON value of the reader of YAML with every double that is an integer within
// ±(2^53 − 1) — 50.0 or 5e1 — as that integer, as the canonical view holds it. Any other
// double stays, and the canonical text refuses it.
func integers(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for key, member := range v {
			v[key] = integers(member)
		}
	case []any:
		for i, element := range v {
			v[i] = integers(element)
		}
	case float64:
		if v == math.Trunc(v) && math.Abs(v) <= canonical.MaxInteger {
			return int64(v)
		}
	}
	return value
}

// memberMap gives the object under member of view, made empty when view has none.
func memberMap(view map[string]any, member string) map[string]any {
	entries, _ := view[member].(map[string]any)
	if entries == nil {
		entries = map[string]any{}
		view[member] = entries
	}
	return entries
}
