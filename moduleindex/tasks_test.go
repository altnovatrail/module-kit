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

const times = formatv0.ModuleID("example/times-tables")

// The times tables 0.2.0 and 0.3.0 of the vectors of withdrawn tasks: both hold missing-factor, a
// template, seven-by-eight and six-by-nine.
func taskTables(t testing.TB) *modulepackage.Package {
	return pkg(t, "task-withdrawal", "times-tables")
}
func taskTables030(t testing.TB) *modulepackage.Package {
	return pkg(t, "new-version-holds-a-withdrawn-task", "times-tables")
}

func entryOfTables(t testing.TB, release formatv0.Release, tasks formatv0.WithdrawnTasks) formatv0.Entry {
	entry := entryOf(taskTables(t), release)
	entry.WithdrawnTasks = tasks
	return entry
}

func tablesIndex(versions map[formatv0.ModuleVersion]formatv0.Entry) formatv0.ModuleIndex {
	return formatv0.ModuleIndex{ModuleFormatVersion: "0.12", Modules: map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry{times: versions}}
}

// A task that any version of a module names is withdrawn of the whole module, whatever the version
// and its state, by the reason of the newest version that names it; and the index stays as it was.
func TestWithdrawnTasks(t *testing.T) {
	index := formatv0.ModuleIndex{Modules: map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry{
		"example/a": {
			"0.9.0":  {ModuleFormatVersion: "0.3", WithdrawnTasks: formatv0.WithdrawnTasks{"of-an-old-format": "wrong_key", "twice": "answer_leak"}},
			"0.10.0": {ModuleFormatVersion: "0.12", Withdrawn: reason("wrong_key"), WithdrawnTasks: formatv0.WithdrawnTasks{"twice": "wrong_key", "later": "bad_picture"}},
			"0.11.0": {ModuleFormatVersion: "0.12"},
			"x":      {ModuleFormatVersion: "0.12", WithdrawnTasks: formatv0.WithdrawnTasks{"twice": "unsuitable_content", "of-no-version": "answer_leak"}},
		},
		"example/b": {"0.1.0": {ModuleFormatVersion: "0.12"}},
	}}
	before := clone(index)
	want := formatv0.WithdrawnTasks{"of-an-old-format": "wrong_key", "twice": "wrong_key", "later": "bad_picture", "of-no-version": "answer_leak"}
	if got := WithdrawnTasks(index, "example/a"); !reflect.DeepEqual(got, want) {
		t.Errorf("WithdrawnTasks = %v; want %v", got, want)
	}
	if !reflect.DeepEqual(index, before) {
		t.Errorf("WithdrawnTasks changed the index: %+v", index)
	}
	for _, id := range []formatv0.ModuleID{"example/b", "example/none"} {
		if got := WithdrawnTasks(index, id); got != nil {
			t.Errorf("WithdrawnTasks(%s) = %v; want none", id, got)
		}
	}
}

func TestHoldsWithdrawn(t *testing.T) {
	next := taskTables030(t)
	for _, c := range []struct {
		name  string
		tasks formatv0.WithdrawnTasks
		want  string
	}{
		{"none withdrawn", nil, ""},
		{"a task it does not hold", formatv0.WithdrawnTasks{"nine-by-nine": "wrong_key"}, ""},
		{"one", formatv0.WithdrawnTasks{"seven-by-eight": "answer_leak", "nine-by-nine": "wrong_key"},
			"module-index.tasks-not-withdrawn: example/times-tables 0.3.0: it is a new version, and holds the withdrawn task seven-by-eight: a mended task takes a new ID"},
		{"two, a template among them", formatv0.WithdrawnTasks{"seven-by-eight": "wrong_key", "missing-factor": "wrong_key"},
			"module-index.tasks-not-withdrawn: example/times-tables 0.3.0: it is a new version, and holds the withdrawn tasks missing-factor, seven-by-eight: a mended task takes a new ID"},
	} {
		breach, ok := HoldsWithdrawn(tablesIndex(map[formatv0.ModuleVersion]formatv0.Entry{"0.2.0": entryOfTables(t, "v0.2.0", c.tasks)}), next)
		if ok != (c.want != "") || ok && breach.String() != c.want {
			t.Errorf("%s: %v, %t; want %q", c.name, breach, ok, c.want)
		}
	}
}

// A withdrawal of a task that breaks a rule refuses the build, with every breach, and a version new
// in the release is held to the withdrawals of the release itself.
func TestBuildRefusesTasks(t *testing.T) {
	previous := textOf(t, tablesIndex(map[formatv0.ModuleVersion]formatv0.Entry{
		"0.1.0": {ModuleFormatVersion: "0.11", PackageDigest: smallest(t).Digest, Release: "v0.1.0"},
		"0.2.0": entryOfTables(t, "v0.2.0", formatv0.WithdrawnTasks{"missing-factor": "unsuitable_content"}),
	}))
	for _, c := range []struct {
		name        string
		packages    []*modulepackage.Package
		withdrawals formatv0.TaskWithdrawals
		want        []string
	}{
		{"a version and a module that are not there", []*modulepackage.Package{taskTables(t)}, formatv0.TaskWithdrawals{
			times: {"0.1.5": {"seven-by-eight": "wrong_key", "six-by-nine": "wrong_key"}}, "example/other": {"1.0.0": {"a": "wrong_key"}}},
			[]string{
				"module-index.known-withdrawals: example/other 1.0.0: the release withdraws tasks of it, and the index names no such version",
				"module-index.known-withdrawals: example/times-tables 0.1.5: the release withdraws tasks of it, and the index names no such version",
			}},
		{"a task that is not there, and another reason", []*modulepackage.Package{taskTables(t)},
			formatv0.TaskWithdrawals{times: {"0.2.0": {"seven-by-nine": "wrong_key", "missing-factor": "wrong_key"}}},
			[]string{
				"module-index.entries-kept: example/times-tables 0.2.0: its task missing-factor is withdrawn for unsuitable_content, and the release withdraws it for wrong_key: a withdrawal keeps its reason",
				"module-index.known-withdrawals: example/times-tables 0.2.0: the release withdraws its task seven-by-nine for wrong_key, and it holds no such task",
			}},
		{"a new version with one withdrawn before and one now", []*modulepackage.Package{taskTables030(t)},
			formatv0.TaskWithdrawals{times: {"0.1.0": {"six-by-nine": "wrong_key"}}},
			[]string{"module-index.tasks-not-withdrawn: example/times-tables 0.3.0: it is a new version, and holds the withdrawn tasks missing-factor, six-by-nine: a mended task takes a new ID"}},
	} {
		text, err := Build(Release{Previous: previous, Tag: "v0.4.0", Packages: c.packages, WithdrawnTasks: c.withdrawals})
		var refusal *Refusal
		if !errors.As(err, &refusal) || text != nil {
			t.Errorf("%s: Build = %s, %v; want a refusal", c.name, text, err)
			continue
		}
		var got []string
		for _, b := range refusal.Breaches {
			got = append(got, b.String())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the breaches are\n%s\nwant\n%s", c.name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

// The build marks a task of a version whose package it is not given, since it cannot tell whether
// the version holds it, and changes neither the release's withdrawals nor the marks before them.
func TestBuildWithdrawsTasks(t *testing.T) {
	previous := tablesIndex(map[formatv0.ModuleVersion]formatv0.Entry{
		"0.1.0": {ModuleFormatVersion: "0.11", PackageDigest: smallest(t).Digest, Release: "v0.1.0", WithdrawnTasks: formatv0.WithdrawnTasks{"a": "answer_leak"}},
		"0.2.0": entryOfTables(t, "v0.2.0", nil),
	})
	withdrawals := formatv0.TaskWithdrawals{times: {"0.1.0": {"b": "wrong_key"}, "0.2.0": {"six-by-nine": "wrong_key"}}}
	text, err := Build(Release{Previous: textOf(t, previous), Tag: "v0.3.0", Packages: []*modulepackage.Package{taskTables(t)}, WithdrawnTasks: withdrawals})
	if err != nil {
		t.Fatal(err)
	}
	want := clone(previous)
	older := want.Modules[times]["0.1.0"]
	older.WithdrawnTasks = formatv0.WithdrawnTasks{"a": "answer_leak", "b": "wrong_key"}
	want.Modules[times]["0.1.0"] = older
	want.Modules[times]["0.2.0"] = entryOfTables(t, "v0.2.0", formatv0.WithdrawnTasks{"six-by-nine": "wrong_key"})
	if string(text) != string(textOf(t, want)) {
		t.Errorf("Build = %s; want %s", text, textOf(t, want))
	}
	if !reflect.DeepEqual(withdrawals, formatv0.TaskWithdrawals{times: {"0.1.0": {"b": "wrong_key"}, "0.2.0": {"six-by-nine": "wrong_key"}}}) {
		t.Errorf("Build changed the withdrawals: %v", withdrawals)
	}
}

// Withdrawals of tasks not in their form are no release: an empty object at any level, a reason that
// no task has, an ID that is no task's.
func TestBuildErrorsOfTasks(t *testing.T) {
	for name, withdrawals := range map[string]formatv0.TaskWithdrawals{
		"none":            {},
		"no version":      {times: {}},
		"no task":         {times: {"0.2.0": {}}},
		"a bundle's":      {times: {"0.2.0": {"six-by-nine": "dangerous_bundle"}}},
		"no ID of a task": {times: {"0.2.0": {"Six by nine": "wrong_key"}}},
	} {
		text, err := Build(Release{First: true, Tag: "v0.1.0", Packages: []*modulepackage.Package{taskTables(t)}, WithdrawnTasks: withdrawals})
		if !errors.Is(err, ErrRelease) || text != nil || !strings.Contains(err.Error(), "$defs/task_withdrawals") {
			t.Errorf("%s: Build = %s, %v; want ErrRelease", name, text, err)
		}
	}
}
