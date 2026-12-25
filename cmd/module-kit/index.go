package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/yaml"
	"github.com/altnovatrail/module-kit/module"
	"github.com/altnovatrail/module-kit/moduleindex"
)

// index builds the module index of a release of modules within the shared release:
//
//	module-kit index (--previous <module-index.json> | --first) --tag vX.Y.Z
//	    (--withdrawals <withdrawals.yaml> | --no-withdrawals)
//	    (--withdrawn-tasks <withdrawn-tasks.yaml> | --no-withdrawn-tasks) (--courses <folder> | --no-courses)
//	    (--withdrawn-bundles <withdrawn-bundles.json> | --no-withdrawn-bundles) --out <file> <package folder>...
//
// What there is not — a previous index, withdrawals of versions or of tasks, course files,
// withdrawn bundles — the command hears by a flag of its own, not by a file it could not find:
// --previous with an empty path is no command line, so a release whose previous index was not
// handed over fails rather than start a new index. Each package folder is a package as files, as
// build writes it, read by the chain of digests from its inventory.json. The folder of --courses
// holds the course files of the release, each a file whose name ends in .yaml, and nothing else.
// The index goes to out, which must not exist yet. A release that breaks a rule of the index, or
// has a course file that the format refuses, exits 1 with every breach on stdout; one whose
// previous index, tag, withdrawals, packages or course files cannot be read exits 2.
// --withdrawn-bundles names withdrawn-bundles.json of the release of widgets that the modules pin,
// which a release needs once a version of its index pins a widget bundle: with
// --no-withdrawn-bundles, such a release exits 2.
func index(_ context.Context, args []string, stdout io.Writer) (int, error) {
	f := newFlags()
	var previous, withdrawals, withdrawnTasks optional
	f.Var(&previous, "previous", "")
	first := f.Bool("first", false, "")
	tag := f.String("tag", "", "")
	f.Var(&withdrawals, "withdrawals", "")
	noWithdrawals := f.Bool("no-withdrawals", false, "")
	f.Var(&withdrawnTasks, "withdrawn-tasks", "")
	noWithdrawnTasks := f.Bool("no-withdrawn-tasks", false, "")
	var courses optional
	f.Var(&courses, "courses", "")
	noCourses := f.Bool("no-courses", false, "")
	var withdrawnBundles optional
	f.Var(&withdrawnBundles, "withdrawn-bundles", "")
	noWithdrawnBundles := f.Bool("no-withdrawn-bundles", false, "")
	out := f.String("out", "", "")
	if err := f.Parse(args); err != nil {
		return statusFailed, usageOf(err)
	}
	if err := errors.Join(oneOf(&previous, *first), oneOf(&withdrawals, *noWithdrawals),
		oneOf(&withdrawnTasks, *noWithdrawnTasks), oneOf(&courses, *noCourses), oneOf(&withdrawnBundles, *noWithdrawnBundles)); err != nil ||
		*tag == "" || *out == "" || f.NArg() == 0 {
		return statusFailed, usageOf(err)
	}
	release := moduleindex.Release{First: *first, Tag: formatv0.Release(*tag)}
	if previous.set {
		data, err := os.ReadFile(previous.value)
		if err != nil {
			return statusFailed, fmt.Errorf("the previous index: %w", err)
		}
		release.Previous = data
	}
	if withdrawals.set {
		w, err := readWithdrawals[formatv0.Withdrawals]("the withdrawals", withdrawals.value, "withdrawals")
		if err != nil {
			return statusFailed, err
		}
		release.Withdrawals = w
	}
	if withdrawnTasks.set {
		w, err := readWithdrawals[formatv0.TaskWithdrawals]("the withdrawals of tasks", withdrawnTasks.value, "task_withdrawals")
		if err != nil {
			return statusFailed, err
		}
		release.WithdrawnTasks = w
	}
	if withdrawnBundles.set {
		data, err := os.ReadFile(withdrawnBundles.value)
		if err != nil {
			return statusFailed, fmt.Errorf("the withdrawn bundles: %w", err)
		}
		if release.WithdrawnBundles, err = moduleindex.ReadWithdrawnBundles(data); err != nil {
			return statusFailed, err
		}
	}
	for _, dir := range f.Args() {
		pkg, err := readPackage(dir, true)
		if err != nil {
			return statusFailed, err
		}
		release.Packages = append(release.Packages, pkg)
	}
	// The course files last, so that an input that cannot be read is code 2 before a refusal.
	if courses.set {
		var report bytes.Buffer
		read, refused, err := readCourses(courses.value, &report)
		if err != nil {
			return statusFailed, err
		}
		if refused > 0 {
			fmt.Fprint(stdout, report.String())
			fmt.Fprintf(stdout, "the format %s refuses %d %s of %s, so it has no index\n", module.FormatVersion, refused,
				plural(refused, "course file", "course files"), *tag)
			return statusRefused, nil
		}
		release.Courses = read
	}
	text, err := moduleindex.Build(release)
	var refusal *moduleindex.Refusal
	if errors.As(err, &refusal) {
		for _, b := range refusal.Breaches {
			fmt.Fprintln(stdout, b)
		}
		fmt.Fprintf(stdout, "the release %s breaks the rules of the module index, so it has no index: %d %s\n",
			*tag, len(refusal.Breaches), plural(len(refusal.Breaches), "breach", "breaches"))
		return statusRefused, nil
	}
	if err != nil {
		return statusFailed, err
	}
	if err := writeNew(*out, text); err != nil {
		return statusFailed, err
	}
	fmt.Fprintf(stdout, "the module index of %s, of %d %s and %d %s, is in %s\n", *tag, len(release.Packages),
		plural(len(release.Packages), "package", "packages"), len(release.Courses), plural(len(release.Courses), "course file", "course files"), *out)
	return statusAccepted, nil
}

// readCourses reads the course files of a release, every file of the folder dir, whose names end
// in .yaml, in the order of their names, and gives the courses. It writes the breaches of each file
// that the format refuses to stdout, each with its path from dir, and gives how many files it
// refused: then the courses are none. The error is a folder that cannot be read, one that holds
// something else than course files, or a file that the reader of YAML cannot read.
func readCourses(dir string, stdout io.Writer) ([]formatv0.Course, int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, fmt.Errorf("the course files: %w", err)
	}
	var courses []formatv0.Course
	refused := 0
	for _, e := range entries {
		file := filepath.Join(dir, e.Name())
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".yaml") {
			return nil, 0, fmt.Errorf("the course files: %s is no file whose name ends in .yaml, and the folder holds course files alone", file)
		}
		c, report, err := readCourse(file)
		if err != nil {
			return nil, 0, err
		}
		if len(report.Breaches) > 0 {
			writeBreaches(stdout, file, report)
			refused++
			continue
		}
		courses = append(courses, c)
	}
	if refused > 0 {
		return nil, refused, nil
	}
	return courses, 0, nil
}

// readWithdrawals reads a file of withdrawals of a release, withdrawals.yaml of modules or
// withdrawn-tasks.yaml: YAML by the rules of the format, in the form of the definition def of
// module-index.schema.json, which T is the type of. what names the file in an error. An empty file
// withdraws nothing, and is no file of withdrawals: a release that withdraws none says so by a flag.
func readWithdrawals[T any](what, file, def string) (T, error) {
	var none T
	data, err := os.ReadFile(file)
	if err != nil {
		return none, fmt.Errorf("%s: %w", what, err)
	}
	value, err := yaml.Read(data)
	if err != nil {
		return none, fmt.Errorf("%s, %s: %w", what, file, err)
	}
	if errs := schema.Validate("module-index.schema.json#/$defs/"+def, value); len(errs) > 0 {
		return none, fmt.Errorf("%s, %s, are not in the form of $defs/%s of module-index.schema.json: %s %s: %s",
			what, file, def, errs[0].Pointer(), errs[0].Keyword, errs[0].Message)
	}
	w, err := schema.Decode[T](value)
	if err != nil {
		return none, fmt.Errorf("%s, %s: %w", what, file, err)
	}
	return w, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
