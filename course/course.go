package course

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/yaml"
	"github.com/altnovatrail/module-kit/module"
)

// The rules of a course that its schema cannot say: its grades stand in ascending order, no grade
// twice, and no module stands at two grades (RuleGrades); and no translation is in its explanation
// language, in which its title and description stand already (RuleTranslations).
const (
	RuleGrades       = "course.grades"
	RuleTranslations = "course.translations"
)

// Rules lists the rules of a course, in the order the format lists them.
var Rules = []string{RuleGrades, RuleTranslations}

// The schema of a course and the field at its root that names the format version, at the same
// place as in a manifest.
const (
	schemaFile   = "course.schema.json"
	versionField = "module_format_version"
)

// Check reads a course file and checks it by the format version module-kit reads: by the YAML
// rules, by the format version it names, against course.schema.json and by course.grades. A course
// that names a version module-kit does not read breaks manifest.format-version alone, as a manifest
// does, since the rest of it is written by rules module-kit does not know. Its breaches have no
// path, as those of module.CheckFile; the caller names the file. The error is for a file that the
// reader of YAML cannot read, though the format may accept it.
func Check(data []byte) (module.Report, error) {
	_, report, err := Read(data)
	return report, err
}

// Read is Check, and gives besides the course when the report has no breach: the value of its file
// as it is, with no default filled in, as the module index holds it. The breaches stand in the order
// of their places — the line and column, then the value, member by member —, and at one place in the
// order of their rules, keywords and messages, so that the report is the same on every run.
func Read(data []byte) (formatv0.Course, module.Report, error) {
	c, report, err := read(data)
	slices.SortStableFunc(report.Breaches, func(a, b module.Breach) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column), schema.ComparePointers(a.Pointer, b.Pointer),
			strings.Compare(a.Rule, b.Rule), strings.Compare(a.Keyword, b.Keyword), strings.Compare(a.Message, b.Message))
	})
	return c, report, err
}

func read(data []byte) (formatv0.Course, module.Report, error) {
	value, err := yaml.Read(data)
	var refusal *yaml.Refusal
	if errors.As(err, &refusal) {
		var report module.Report
		for _, b := range refusal.Breaches {
			report.Breaches = append(report.Breaches, module.Breach{Rule: b.Rule, Line: b.Line, Column: b.Column, Message: b.Message})
		}
		return formatv0.Course{}, report, nil
	}
	if err != nil {
		return formatv0.Course{}, module.Report{}, err
	}
	if b, other := otherVersion(value); other {
		return formatv0.Course{}, module.Report{Breaches: []module.Breach{b}}, nil
	}
	var report module.Report
	for _, e := range schema.Validate(schemaFile, value) {
		report.Breaches = append(report.Breaches, module.Breach{Keyword: e.Keyword, Pointer: e.Pointer(), Message: e.Message})
	}
	if len(report.Breaches) > 0 {
		return formatv0.Course{}, report, nil
	}
	c, err := schema.Decode[formatv0.Course](value)
	if err != nil {
		panic(fmt.Sprintf("course: a course that its schema accepts: %v", err))
	}
	if report.Breaches = Breaches(c); len(report.Breaches) > 0 {
		return formatv0.Course{}, report, nil
	}
	return c, report, nil
}

// otherVersion gives the breach of manifest.format-version, and true, when value is a course that
// names a format version module-kit does not read. One that names no version in the form
// MAJOR.MINOR breaks the schema rather than this rule, as a manifest does.
func otherVersion(value any) (module.Breach, bool) {
	root, _ := value.(map[string]any)
	v, ok := root[versionField].(string)
	if !ok || len(schema.Validate("common.schema.json#/$defs/module_format_version", v)) > 0 || module.ReadsFormat(v) {
		return module.Breach{}, false
	}
	return module.Breach{Rule: module.RuleFormatVersion, Pointer: "#/" + versionField,
		Message: fmt.Sprintf("names the format version %s, and module-kit reads %s alone", v, module.FormatVersion)}, true
}

// Breaches gives what a course that its schema accepts breaks: of course.grades, the first grade
// that does not stand above the one before it, or the first module that stands at a grade already;
// and of course.translations, a translation into its explanation language.
func Breaches(c formatv0.Course) []module.Breach {
	breaches := gradeBreaches(c)
	if _, ok := c.Translations[c.Languages.Explanation]; ok {
		breaches = append(breaches, module.Breach{Rule: RuleTranslations, Pointer: "#/translations/" + string(c.Languages.Explanation),
			Message: fmt.Sprintf("a translation into %s, the course's explanation language, in which its title and description stand already", c.Languages.Explanation)})
	}
	return breaches
}

func gradeBreaches(c formatv0.Course) []module.Breach {
	at := map[formatv0.ModuleID]formatv0.Grade{}
	for i, g := range c.Grades {
		pointer := "#/grades/" + strconv.Itoa(i)
		if i > 0 && g.Grade <= c.Grades[i-1].Grade {
			return []module.Breach{{Rule: RuleGrades, Pointer: pointer, Message: fmt.Sprintf(
				"grade %d stands after grade %d: the grades stand in ascending order, each once", g.Grade, c.Grades[i-1].Grade)}}
		}
		if grade, ok := at[g.Module]; ok {
			return []module.Breach{{Rule: RuleGrades, Pointer: pointer + "/module", Message: fmt.Sprintf(
				"%s stands at grade %d already: a module stands at one grade", g.Module, grade)}}
		}
		at[g.Module] = g.Grade
	}
	return nil
}
