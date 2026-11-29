package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/course"
	"github.com/altnovatrail/module-kit/module"
)

// checkCourse checks the course file that is the one argument and writes its report to stdout: a
// line for each breach, with the file's path as the command line gave it, its place, the ID of its
// rule and what breaks it, in the order of their places; and a last line that says whether the
// format accepts the course.
func checkCourse(_ context.Context, args []string, stdout io.Writer) (int, error) {
	if len(args) != 1 {
		return statusFailed, usageOf(nil)
	}
	file := args[0]
	_, report, err := readCourse(file)
	if err != nil {
		return statusFailed, err
	}
	if len(report.Breaches) > 0 {
		writeBreaches(stdout, file, report)
		return statusRefused, nil
	}
	fmt.Fprintf(stdout, "%s: the course breaks no rule of the format %s\n", file, module.FormatVersion)
	return statusAccepted, nil
}

// readCourse reads the course file at file and checks it, as package course does. The error is a
// file that cannot be read, or that the reader of YAML cannot read.
func readCourse(file string) (formatv0.Course, module.Report, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return formatv0.Course{}, module.Report{}, err
	}
	c, report, err := course.Read(data)
	if err != nil {
		return formatv0.Course{}, module.Report{}, fmt.Errorf("%s: %w", file, err)
	}
	return c, report, nil
}

// writeBreaches writes the report of a refused course file: its breaches, each with the file's path,
// and a last line that counts them.
func writeBreaches(w io.Writer, file string, report module.Report) {
	for _, b := range report.Breaches {
		b.Path = file
		fmt.Fprintln(w, b)
	}
	fmt.Fprintf(w, "%s: the format %s refuses the course: %d %s\n", file, module.FormatVersion, len(report.Breaches),
		plural(len(report.Breaches), "breach", "breaches"))
}
