package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altnovatrail/spec"
)

// What index cannot build is status 2, said on stderr, and writes nothing: a command line it does
// not take, a previous index, withdrawals, withdrawn tasks or bundles or course files it cannot read, a
// version that pins a widget bundle with no list of withdrawn bundles, a package folder that is
// none, an out that exists already.
func TestIndexFails(t *testing.T) {
	packages := buildPackages(t, "vectors/indexes/first-release/modules")
	exists := writeTemp(t, "module-index.json", []byte("{}"))
	notIndex := writeTemp(t, "previous.json", []byte("not JSON"))
	badWithdrawals := writeTemp(t, "withdrawals.yaml", []byte("\"example/smallest\": {\"0.1.0\": \"lost\"}\n"))
	badTasks := writeTemp(t, "withdrawn-tasks.yaml", []byte("\"example/smallest\": {\"0.1.0\": {a: dangerous_bundle}}\n"))
	notYAML := writeTemp(t, "withdrawals.yaml", []byte("a: [\n"))
	notJSON := writeTemp(t, "withdrawn-bundles.json", []byte("{"))
	badBundles := writeTemp(t, "withdrawn-bundles.json", []byte(`{"withdrawn":[{"kind":"cards"}]}`))
	pinning := buildPackages(t, "vectors/indexes/bundle-withdrawn/modules")
	out := func() string { return filepath.Join(t.TempDir(), "module-index.json") }
	base := []string{"--tag", "v0.1.0", "--no-withdrawals", "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--no-courses"}
	notCourse := t.TempDir()
	if err := os.WriteFile(filepath.Join(notCourse, "README.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The flags but those of the course files.
	withoutCourses := []string{"--tag", "v0.1.0", "--no-withdrawals", "--no-withdrawn-tasks", "--no-withdrawn-bundles"}
	// The flags but those of the withdrawn bundles.
	withoutBundles := []string{"--first", "--tag", "v0.1.0", "--no-withdrawals", "--no-withdrawn-tasks", "--no-courses"}
	// The flags but those of the withdrawn tasks.
	withoutTasks := []string{"--first", "--tag", "v0.1.0", "--no-withdrawals", "--no-courses", "--no-withdrawn-bundles"}
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"neither --previous nor --first", append([]string{"--out", out()}, append(base, packages...)...), "usage:"},
		{"both --previous and --first", append([]string{"--first", "--previous", exists, "--out", out()}, append(base, packages...)...), "usage:"},
		{"an empty --previous", append([]string{"--previous", "", "--out", out()}, append(base, packages...)...), "an empty path names no file"},
		{"--previous twice", append([]string{"--previous", exists, "--previous", exists, "--out", out()}, append(base, packages...)...), "given twice"},
		{"neither --withdrawals nor --no-withdrawals", append([]string{"--first", "--tag", "v0.1.0", "--no-courses", "--no-withdrawn-bundles", "--out", out()}, packages...), "usage:"},
		{"neither --courses nor --no-courses", append([]string{"--first", "--out", out()}, append(withoutCourses, packages...)...), "usage:"},
		{"both --courses and --no-courses", append([]string{"--first", "--courses", t.TempDir(), "--out", out()}, append(base, packages...)...), "usage:"},
		{"a folder of courses that does not exist", append([]string{"--first", "--courses", filepath.Join(t.TempDir(), "none"), "--out", out()}, append(withoutCourses, packages...)...), "the course files"},
		{"a folder of courses with another file", append([]string{"--first", "--courses", notCourse, "--out", out()}, append(withoutCourses, packages...)...), "the folder holds course files alone"},
		{"no package", append([]string{"--first", "--out", out()}, base...), "usage:"},
		{"no --out", append([]string{"--first"}, append(base, packages...)...), "usage:"},
		{"no --tag", append([]string{"--first", "--no-withdrawals", "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--no-courses", "--out", out()}, packages...), "usage:"},
		{"an unknown flag", append([]string{"--first", "--colour", "--out", out()}, append(base, packages...)...), "usage:"},
		{"a previous index that does not exist", append([]string{"--previous", filepath.Join(t.TempDir(), "none.json"), "--out", out()}, append(base, packages...)...), "the previous index"},
		{"a previous index that is no index", append([]string{"--previous", notIndex, "--out", out()}, append(base, packages...)...), "the previous index cannot be read"},
		{"withdrawals that do not exist", append([]string{"--first", "--tag", "v0.1.0", "--withdrawals", filepath.Join(t.TempDir(), "none.yaml"), "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--no-courses", "--out", out()}, packages...), "the withdrawals"},
		{"withdrawals that are not YAML", append([]string{"--first", "--tag", "v0.1.0", "--withdrawals", notYAML, "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--no-courses", "--out", out()}, packages...), "the withdrawals"},
		{"withdrawals with an unknown reason", append([]string{"--first", "--tag", "v0.1.0", "--withdrawals", badWithdrawals, "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--no-courses", "--out", out()}, packages...), "not in the form of $defs/withdrawals"},
		{"neither --withdrawn-tasks nor --no-withdrawn-tasks", append([]string{"--out", out()}, append(withoutTasks, packages...)...), "usage:"},
		{"both --withdrawn-tasks and --no-withdrawn-tasks", append([]string{"--withdrawn-tasks", badTasks, "--no-withdrawn-tasks", "--out", out()}, append(withoutTasks, packages...)...), "usage:"},
		{"withdrawn tasks that do not exist", append([]string{"--withdrawn-tasks", filepath.Join(t.TempDir(), "none.yaml"), "--out", out()}, append(withoutTasks, packages...)...), "the withdrawals of tasks"},
		{"withdrawn tasks that are not YAML", append([]string{"--withdrawn-tasks", notYAML, "--out", out()}, append(withoutTasks, packages...)...), "the withdrawals of tasks"},
		{"withdrawn tasks for a reason of a version alone", append([]string{"--withdrawn-tasks", badTasks, "--out", out()}, append(withoutTasks, packages...)...), "not in the form of $defs/task_withdrawals"},
		{"neither --withdrawn-bundles nor --no-withdrawn-bundles", append([]string{"--out", out()}, append(withoutBundles, packages...)...), "usage:"},
		{"withdrawn bundles that do not exist", append([]string{"--withdrawn-bundles", filepath.Join(t.TempDir(), "none.json"), "--out", out()}, append(withoutBundles, packages...)...), "the withdrawn bundles"},
		{"withdrawn bundles that are no JSON", append([]string{"--withdrawn-bundles", notJSON, "--out", out()}, append(withoutBundles, packages...)...), "no JSON text"},
		{"withdrawn bundles out of their schema", append([]string{"--withdrawn-bundles", badBundles, "--out", out()}, append(withoutBundles, packages...)...), "withdrawn-bundles.schema.json"},
		{"a version that pins a bundle, with no list of withdrawn bundles", append([]string{"--no-withdrawn-bundles", "--out", out()}, append(withoutBundles, pinning...)...), "no list of withdrawn bundles"},
		{"a tag that is none", append([]string{"--first", "--tag", "0.1", "--no-withdrawals", "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--no-courses", "--out", out()}, packages...), "not one of a release"},
		{"a folder that is no package", append([]string{"--first", "--out", out()}, append(base, t.TempDir())...), "holds no package"},
		{"an out that exists", append([]string{"--first", "--out", exists}, append(base, packages...)...), "exists already"},
		{"an out in no folder", append([]string{"--first", "--out", filepath.Join(t.TempDir(), "none", "module-index.json")}, append(base, packages...)...), "none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), append([]string{"index"}, c.args...), &stdout, &stderr)
			if status != statusFailed || stdout.Len() > 0 || !strings.Contains(stderr.String(), c.want) {
				t.Errorf("status %d, stdout %q, stderr %q; want 2 and %q", status, stdout.String(), stderr.String(), c.want)
			}
		})
	}
	if data, err := os.ReadFile(exists); err != nil || string(data) != "{}" {
		t.Errorf("an out that existed was changed: %q, %v", data, err)
	}
}

// index writes the index where nothing was, and leaves nothing beside it.
func TestIndexWrites(t *testing.T) {
	packages := buildPackages(t, "vectors/indexes/first-release/modules")
	parent := t.TempDir()
	out := filepath.Join(parent, "module-index.json")
	var stdout, stderr bytes.Buffer
	args := append([]string{"index", "--first", "--tag", "v0.1.0", "--no-withdrawals", "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--no-courses", "--out", out}, packages...)
	if status := run(context.Background(), args, &stdout, &stderr); status != statusAccepted {
		t.Fatalf("status %d, %s", status, stderr.String())
	}
	if want := "the module index of v0.1.0, of 2 packages and 0 course files, is in "; !strings.HasPrefix(stdout.String(), want) {
		t.Errorf("stdout %q, want it to begin %q", stdout.String(), want)
	}
	if entries, _ := os.ReadDir(parent); len(entries) != 1 {
		t.Errorf("index left %d entries beside the file, want none", len(entries)-1)
	}
}

// A course file that the format refuses refuses the release: index exits 1 with the breaches of
// each such file and a line that counts the files, and writes no index.
func TestIndexRefusesCourses(t *testing.T) {
	packages := buildPackages(t, "vectors/indexes/first-release/modules")
	folder := t.TempDir()
	descending, err := fs.ReadFile(spec.Format, "vectors/rules/course.grades/descending.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "descending.yaml"), descending, 0o644); err != nil {
		t.Fatal(err)
	}
	other := strings.Replace(string(descending), "\"0.12\"", "\"0.4\"", 1)
	if err := os.WriteFile(filepath.Join(folder, "earlier.yaml"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "module-index.json")
	var stdout, stderr bytes.Buffer
	args := append([]string{"index", "--first", "--tag", "v0.1.0", "--no-withdrawals", "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--courses", folder, "--out", out}, packages...)
	status := run(context.Background(), args, &stdout, &stderr)
	want := filepath.Join(folder, "descending.yaml") + " #/grades/1: course.grades: grade 1 stands after grade 2: the grades stand in ascending order, each once\n" +
		filepath.Join(folder, "descending.yaml") + ": the format 0.12 refuses the course: 1 breach\n" +
		filepath.Join(folder, "earlier.yaml") + " #/module_format_version: manifest.format-version: names the format version 0.4, and module-kit reads 0.12 alone\n" +
		filepath.Join(folder, "earlier.yaml") + ": the format 0.12 refuses the course: 1 breach\n" +
		"the format 0.12 refuses 2 course files of v0.1.0, so it has no index\n"
	if status != statusRefused || stdout.String() != want || stderr.Len() > 0 {
		t.Errorf("status %d, stdout %q, stderr %q; want 1 and %q", status, stdout.String(), stderr.String(), want)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a refused release wrote %s", out)
	}
	// A package folder that cannot be read is code 2 before the refusal of a course file.
	stdout.Reset()
	stderr.Reset()
	args = []string{"index", "--first", "--tag", "v0.1.0", "--no-withdrawals", "--no-withdrawn-tasks", "--no-withdrawn-bundles", "--courses", folder, "--out", out, t.TempDir()}
	if status := run(context.Background(), args, &stdout, &stderr); status != statusFailed || stdout.Len() > 0 {
		t.Errorf("status %d, stdout %q, stderr %q; want 2 and nothing on stdout", status, stdout.String(), stderr.String())
	}
}
