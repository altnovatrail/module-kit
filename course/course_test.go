package course

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/altnovatrail/spec"
	"github.com/altnovatrail/spec/types/formatv0"
)

func example(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(spec.Format, "examples/course/valid/"+name+".yaml")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The rules of a course are those of the format's text whose IDs begin with course., in its order.
func TestRulesAreTheFormats(t *testing.T) {
	data, err := fs.ReadFile(spec.Format, "README.md")
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, "| `course.") {
			id, _, _ := strings.Cut(strings.TrimPrefix(line, "| `"), "`")
			listed = append(listed, id)
		}
	}
	if !slices.Equal(listed, Rules) {
		t.Errorf("format/README.md lists the rules %v of a course, and Rules is %v", listed, Rules)
	}
}

// Read gives the course of a file it accepts as the file has it, with no default filled in.
func TestReadKeepsTheFile(t *testing.T) {
	c, report, err := Read(example(t, "one-grade"))
	if err != nil || len(report.Breaches) > 0 {
		t.Fatalf("Read = %v, %v", report, err)
	}
	if c.Evolving != nil || len(c.Grades) != 1 || c.ID == "" {
		t.Errorf("Read = %+v; want one grade and no evolving", c)
	}
	c, _, _ = Read(example(t, "olympiad-tasks"))
	if c.Evolving == nil || !*c.Evolving || len(c.Grades) != 6 {
		t.Errorf("Read of olympiad-tasks = %+v; want six grades and evolving", c)
	}
}

// What Check refuses, by the place and the rule or keyword of each breach: a course of another
// format version for that alone, a version of no form by the schema, a file that is not YAML by the
// rules of YAML, and the rule of the grades at its first breach.
func TestCheckRefuses(t *testing.T) {
	valid := string(example(t, "olympiad-tasks"))
	for _, c := range []struct {
		name, data string
		want       []string
	}{
		{"another format version", strings.Replace(valid, `"0.11"`, `"0.4"`, 1) + "colour: red\n",
			[]string{"#/module_format_version: manifest.format-version: names the format version 0.4, and module-kit reads 0.11 alone"}},
		{"a version of no form", strings.Replace(valid, `"0.11"`, `"0.05"`, 1), []string{"#/module_format_version: schema pattern: "}},
		{"a key twice", valid + "title: Again\n", []string{"yaml.unique-keys"}},
		{"a grade below 1", strings.Replace(valid, "grade: 2", "grade: 0", 1), []string{"#/grades/1/grade: schema minimum: "}},
		{"a grade twice", strings.Replace(valid, "grade: 3", "grade: 2", 1),
			[]string{"#/grades/2: course.grades: grade 2 stands after grade 2: the grades stand in ascending order, each once"}},
		{"a module twice", strings.Replace(valid, "olympiad-tasks-3", "olympiad-tasks-1", 1),
			[]string{"#/grades/2/module: course.grades: novatrail/olympiad-tasks-1 stands at grade 1 already: a module stands at one grade"}},
	} {
		report, err := Check([]byte(c.data))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(report.Breaches) != len(c.want) {
			t.Errorf("%s: the report is\n%s\nwant %q", c.name, report, c.want)
			continue
		}
		for i, b := range report.Breaches {
			if !strings.Contains(b.String(), c.want[i]) {
				t.Errorf("%s: breach %q; want it to hold %q", c.name, b, c.want[i])
			}
		}
	}
}

// Breaches finds nothing in grades that ascend, each module once.
func TestBreachesAccepts(t *testing.T) {
	c := formatv0.Course{Grades: []formatv0.CourseGrade{{Grade: 1, Module: "example/a"}, {Grade: 3, Module: "example/b"}}}
	if got := Breaches(c); got != nil {
		t.Errorf("Breaches = %v", got)
	}
}

// The breaches of a course stand in the order of their places, the same on every run, though the
// validator walks the members of an object in no order.
func TestCheckOrder(t *testing.T) {
	data := []byte("module_format_version: \"0.11\"\nid: 5\nversion: x\ntitle: 3\ndescription: 4\nsubject: 6\nlanguages: 7\ngrades: 8\n")
	first, err := Check(data)
	if err != nil || len(first.Breaches) < 5 {
		t.Fatalf("Check = %v, %v", first, err)
	}
	for range 20 {
		if again, _ := Check(data); again.String() != first.String() {
			t.Fatalf("the report is\n%s\nand again\n%s", first, again)
		}
	}
}
