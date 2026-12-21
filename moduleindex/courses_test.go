package moduleindex

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/modulepackage"
)

// timesCourse is a course of the two modules of the first release, at version.
func timesCourse(version formatv0.ModuleVersion) formatv0.Course {
	return formatv0.Course{
		ModuleFormatVersion: "0.10", ID: "example/times-course", Version: version, Title: "Times tables",
		Description: "The smallest module first, then the times tables.", Subject: "mathematics",
		Languages: formatv0.CourseLanguages{Explanation: "en"},
		Grades:    []formatv0.CourseGrade{{Grade: 1, Module: "example/smallest"}, {Grade: 2, Module: "example/times-tables"}},
	}
}

// firstRelease is the index of the first release, of the two modules of the vector first-release
// and courses.
func firstRelease(t *testing.T, courses ...formatv0.Course) []byte {
	t.Helper()
	text, err := Build(Release{First: true, Tag: "v0.1.0", Packages: bothModules(t), Courses: courses})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func bothModules(t *testing.T) []*modulepackage.Package {
	return []*modulepackage.Package{smallest(t), timesTables(t)}
}

// A course file gets an entry that names the release and holds the course as it is, with no
// default filled in; the next release that holds a file of the course keeps it as it was, whether
// the file of its version comes again or not, and gives a new version an entry of its own. Two
// files of one course and version that are the same course are one.
func TestBuildCourses(t *testing.T) {
	first := mustRead(t, firstRelease(t, timesCourse("0.1.0"), timesCourse("0.1.0")))
	want := map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.CourseEntry{
		"example/times-course": {"0.1.0": {ModuleFormatVersion: "0.10", Release: "v0.1.0", Course: timesCourse("0.1.0")}},
	}
	if !reflect.DeepEqual(first.Courses, want) {
		t.Errorf("the courses of the first release are %+v; want %+v", first.Courses, want)
	}
	evolving := timesCourse("0.2.0")
	evolving.Evolving = new(true)
	for _, courses := range [][]formatv0.Course{{evolving}, {evolving, timesCourse("0.1.0")}} {
		text, err := Build(Release{Previous: firstRelease(t, timesCourse("0.1.0")), Tag: "v0.2.0", Packages: bothModules(t), Courses: courses})
		if err != nil {
			t.Fatal(err)
		}
		want["example/times-course"]["0.2.0"] = formatv0.CourseEntry{ModuleFormatVersion: "0.10", Release: "v0.2.0", Course: evolving}
		if got := mustRead(t, text); !reflect.DeepEqual(got.Courses, want) {
			t.Errorf("the courses of the next release are %+v; want %+v", got.Courses, want)
		}
	}
	if index := mustRead(t, firstRelease(t)); index.Courses != nil {
		t.Errorf("a release with no course file has the courses %+v", index.Courses)
	}
}

// A course that the release holds no file of leaves the index with every version, and the index
// then has no courses; a course that stays and names a module that left breaks
// module-index.course-modules at each of its versions.
func TestBuildCourseLeft(t *testing.T) {
	previous := firstRelease(t, timesCourse("0.1.0"), timesCourse("0.2.0"))
	text, err := Build(Release{Previous: previous, Tag: "v0.2.0", Packages: bothModules(t)})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(text), string(firstRelease(t)); got != want {
		t.Errorf("Build = %s; want %s", got, want)
	}
	_, err = Build(Release{Previous: previous, Tag: "v0.2.0", Packages: []*modulepackage.Package{timesTables(t)},
		Courses: []formatv0.Course{timesCourse("0.2.0")}})
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("Build = %v; want a refusal", err)
	}
	var got []string
	for _, b := range refusal.Breaches {
		got = append(got, b.String())
	}
	want := []string{
		"module-index.course-modules: example/times-course 0.1.0: grade 1 names the module example/smallest, which the index does not name",
		"module-index.course-modules: example/times-course 0.2.0: grade 1 names the module example/smallest, which the index does not name",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the breaches are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Each rule of the courses of the index at each version that breaks it, in the order of the
// course, the version and the rule.
func TestBuildRefusesCourses(t *testing.T) {
	previous := firstRelease(t, timesCourse("0.2.0"))
	changed := timesCourse("0.2.0")
	changed.Title = "Times tables again"
	below := timesCourse("0.1.0")
	unknown := timesCourse("0.3.0")
	unknown.Grades = append(unknown.Grades, formatv0.CourseGrade{Grade: 3, Module: "example/grade-3"})
	asModule := timesCourse("1.0.0")
	asModule.ID = "example/smallest"
	twice, again := timesCourse("0.4.0"), timesCourse("0.4.0")
	again.Description = "Another description."
	// A course in Russian, whose modules have no text in it, refused once though its file comes twice.
	inRussian := timesCourse("0.5.0")
	inRussian.Translations = map[formatv0.LanguageTag]formatv0.CourseTranslation{"ru": {Title: "Таблица умножения", Description: "Шаг за шагом."}}
	_, err := Build(Release{Previous: previous, Tag: "v0.2.0", Packages: bothModules(t),
		Courses: []formatv0.Course{changed, below, unknown, asModule, twice, again, inRussian, inRussian}})
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("Build = %v; want a refusal", err)
	}
	var got []string
	for _, b := range refusal.Breaches {
		got = append(got, b.String())
	}
	want := []string{
		"module-index.course-id: example/smallest 1.0.0: example/smallest is the ID of a module that the index names too: a reader given an ID finds a module or a course, never both",
		"module-index.course-version-above: example/times-course 0.1.0: it is new in the release, and the previous index names 0.2.0 above it: a new version of a course stands above every published one",
		"module-index.one-course: example/times-course 0.2.0: the previous index names it, and the release's course file of it differs: a version of a course is published once",
		"module-index.course-modules: example/times-course 0.3.0: grade 3 names the module example/grade-3, which the index does not name",
		"module-index.one-course: example/times-course 0.4.0: the release has two course files of it, and they differ: a version of a course has one value",
		"module-index.course-languages: example/times-course 0.5.0: it speaks ru, and example/smallest 0.1.0, the module of grade 1, has no text in it: a course speaks the languages of its grades",
		"module-index.course-languages: example/times-course 0.5.0: it speaks ru, and example/times-tables 0.1.0, the module of grade 2, has no text in it: a course speaks the languages of its grades",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the breaches are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A course that package course would not accept is no course of a release, and a previous index
// whose course entry is not what a build writes cannot be read.
func TestBuildCourseErrors(t *testing.T) {
	otherFormat := timesCourse("0.1.0")
	otherFormat.ModuleFormatVersion = "0.4"
	descending := timesCourse("0.1.0")
	slices.Reverse(descending.Grades)
	noGrades := timesCourse("0.1.0")
	noGrades.Grades = nil
	noVersion := timesCourse("0.1")
	packages := bothModules(t)
	for name, c := range map[string]formatv0.Course{"another format version": otherFormat, "grades that descend": descending,
		"no grades": noGrades, "no version": noVersion} {
		if text, err := Build(Release{First: true, Tag: "v0.1.0", Packages: packages, Courses: []formatv0.Course{c}}); !errors.Is(err, ErrRelease) {
			t.Errorf("%s: Build = %s, %v; want ErrRelease", name, text, err)
		}
	}
	previous := string(firstRelease(t, timesCourse("0.1.0")))
	for name, text := range map[string]string{
		"under another version": strings.Replace(previous, `"version":"0.1.0"`, `"version":"0.1.1"`, 1),
		"under another ID":      strings.Replace(previous, `"id":"example/times-course"`, `"id":"example/other-course"`, 1),
	} {
		if text == previous {
			t.Fatalf("%s: the case changes nothing", name)
		}
		if _, err := Build(Release{Previous: []byte(text), Tag: "v0.2.0"}); !errors.Is(err, ErrPrevious) {
			t.Errorf("%s: Build = %v; want ErrPrevious", name, err)
		}
	}
	index := mustRead(t, []byte(previous))
	entry := index.Courses["example/times-course"]["0.1.0"]
	entry.ModuleFormatVersion = "0.4"
	index.Courses["example/times-course"]["0.1.0"] = entry
	if _, err := Build(Release{Previous: textOf(t, index), Tag: "v0.2.0"}); !errors.Is(err, ErrPrevious) {
		t.Errorf("an entry that names another format than its course: Build = %v; want ErrPrevious", err)
	}
}

// Read skips an entry of a course whose format version module-kit does not read, whatever its
// course holds, and a course or the member courses left with none; such an entry still names a
// format version and a release in their forms.
func TestReadCourses(t *testing.T) {
	entry := func(format, release string) string {
		return `{"module_format_version":"` + format + `","release":"` + release + `","course":{"module_format_version":"` + format +
			`","id":"example/c","version":"9.0.0","signed_by":"registry"}}`
	}
	modules := `"modules":{"example/smallest":{"0.1.0":{"module_format_version":"0.10","package_digest":"sha256:fcbe6e68430776b0506c93ab51b155f8e7f92e2b3ecbe03e34e2afb91b4d4d08","release":"v0.1.0"}}}`
	first := string(firstRelease(t, timesCourse("0.1.0")))
	later := strings.Replace(first, `"courses":{`, `"courses":{"example/later":{"9.0.0":`+entry("0.11", "v9.0.0")+`},`, 1)
	if got, want := mustRead(t, []byte(later)), mustRead(t, []byte(first)); !reflect.DeepEqual(got, want) {
		t.Errorf("Read with a course of a later version = %+v; want %+v", got, want)
	}
	if index := mustRead(t, []byte(`{"module_format_version":"0.11",`+modules+`,"courses":{"example/c":{"9.0.0":`+entry("0.11", "v9.0.0")+`}}}`)); index.Courses != nil {
		t.Errorf("Read keeps the courses %+v of a later version", index.Courses)
	}
	for _, text := range []string{
		`{"module_format_version":"0.11",` + modules + `,"courses":{"example/c":{"9.0.0":` + entry("0.11", "9.0.0") + `}}}`,
		`{"module_format_version":"0.11",` + modules + `,"courses":{"example/c":{"9.0.0":` + entry("6", "v9.0.0") + `}}}`,
		`{"module_format_version":"0.10",` + modules + `,"courses":{"example/c":{"9.0.0":` + entry("0.10", "v9.0.0") + `}}}`,
		`{"module_format_version":"0.10",` + modules + `,"courses":{"example/c":[]}}`,
		`{"module_format_version":"0.10",` + modules + `,"courses":{"example/c":{"9.0.0":[]}}}`,
		`{"module_format_version":"0.10",` + modules + `,"courses":[]}`,
		`{"module_format_version":"0.10",` + modules + `,"courses":{}}`,
		`{"module_format_version":"0.10",` + modules + `,"courses":{"example/c":{}}}`,
		strings.Replace(first, `"id":"example/times-course"`, `"id":"example/other-course"`, 1),
		strings.Replace(first, `"version":"0.1.0"`, `"version":"0.1.1"`, 1),
	} {
		if index, err := Read([]byte(text)); !errors.Is(err, ErrNotIndex) {
			t.Errorf("Read(%s) = %+v, %v; want ErrNotIndex", text, index, err)
		}
	}
}

// The current version of a course is its newest by Semantic Versioning whose format version
// module-kit reads.
func TestNewestCourse(t *testing.T) {
	entry := func(format formatv0.ModuleFormatVersion) formatv0.CourseEntry {
		return formatv0.CourseEntry{ModuleFormatVersion: format, Release: "v0.1.0"}
	}
	index := formatv0.ModuleIndex{Courses: map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.CourseEntry{
		"example/a": {"1.2.0": entry("0.10"), "1.10.0": entry("0.10"), "1.9.0": entry("0.10"), "2.0.0": entry("0.11"), "1.11": entry("0.10")},
		"example/b": {"0.1.0": entry("0.4")},
	}}
	for id, want := range map[formatv0.ModuleID]formatv0.ModuleVersion{"example/a": "1.10.0", "example/b": "", "example/none": ""} {
		if got, ok := NewestCourse(index, id); got != want || ok != (want != "") {
			t.Errorf("NewestCourse(%s) = %q, %t; want %q", id, got, ok, want)
		}
	}
}

// WithLatest keeps the courses of the release as they are, and refuses a newest index that lacks
// one or holds it otherwise.
func TestWithLatestCourses(t *testing.T) {
	release := mustRead(t, firstRelease(t, timesCourse("0.1.0")))
	latest := mustRead(t, firstRelease(t, timesCourse("0.1.0"), timesCourse("0.2.0")))
	merged, err := WithLatest(release, latest)
	if err != nil || !reflect.DeepEqual(merged.Courses, release.Courses) {
		t.Errorf("WithLatest = %+v, %v; want the courses %+v", merged.Courses, err, release.Courses)
	}
	if _, err := WithLatest(latest, release); !errors.Is(err, ErrLatest) {
		t.Errorf("WithLatest with a newest index that lacks a course = %v; want ErrLatest", err)
	}
	changed := mustRead(t, firstRelease(t, timesCourse("0.1.0")))
	entry := changed.Courses["example/times-course"]["0.1.0"]
	entry.Release = "v0.2.0"
	changed.Courses["example/times-course"]["0.1.0"] = entry
	if _, err := WithLatest(release, changed); !errors.Is(err, ErrLatest) {
		t.Errorf("WithLatest with a newest index that holds a course otherwise = %v; want ErrLatest", err)
	}
}
