package main

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altnovatrail/spec"
)

// courseFile writes the course file name of spec.Format into a folder of its own, and gives its path.
func courseFile(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(spec.Format, name)
	if err != nil {
		t.Fatal(err)
	}
	return writeTemp(t, path.Base(name), data)
}

// Each valid example of a course is accepted with status 0 and one line, and each test vector of a
// rule of a course is refused with status 1: a line that names the file, the place and the rule, and
// a last line that counts the breaches.
func TestCheckCourse(t *testing.T) {
	valid, err := fs.Glob(spec.Format, "examples/course/valid/*.yaml")
	if err != nil || len(valid) == 0 {
		t.Fatalf("no valid example of a course: %v", err)
	}
	for _, name := range valid {
		file := courseFile(t, name)
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), []string{"check-course", file}, &stdout, &stderr)
		if want := file + ": the course breaks no rule of the format 0.6\n"; status != statusAccepted || stdout.String() != want || stderr.Len() > 0 {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want 0 and %q", name, status, stdout.String(), stderr.String(), want)
		}
	}
	refused, err := fs.Glob(spec.Format, "vectors/rules/course.*/*.yaml")
	if err != nil || len(refused) == 0 {
		t.Fatalf("no vector of a rule of a course: %v", err)
	}
	for _, name := range refused {
		file := courseFile(t, name)
		rule := path.Base(path.Dir(name))
		var stdout, stderr bytes.Buffer
		status := run(context.Background(), []string{"check-course", file}, &stdout, &stderr)
		lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
		if status != statusRefused || len(lines) != 2 || stderr.Len() > 0 || !strings.HasPrefix(lines[0], file+" #/grades/") ||
			!strings.Contains(lines[0], ": "+rule+": ") || lines[1] != file+": the format 0.6 refuses the course: 1 breach" {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want 1 and a breach of %s", name, status, stdout.String(), stderr.String(), rule)
		}
	}
}

// What check-course cannot check is status 2: no course, two, and a file that does not exist.
func TestCheckCourseFails(t *testing.T) {
	file := courseFile(t, "examples/course/valid/one-grade.yaml")
	for _, args := range [][]string{{}, {file, file}, {filepath.Join(t.TempDir(), "none.yaml")}} {
		var stdout, stderr bytes.Buffer
		if status := run(context.Background(), append([]string{"check-course"}, args...), &stdout, &stderr); status != statusFailed ||
			stdout.Len() > 0 || stderr.Len() == 0 {
			t.Errorf("check-course %q: status %d, stdout %q, stderr %q; want 2", args, status, stdout.String(), stderr.String())
		}
	}
}
