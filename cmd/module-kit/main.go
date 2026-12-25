// Command module-kit is the authors' CLI of NovaTrail's module format: check checks a module, and
// warns of a picture that is not opaque; check-course checks a course; build builds a module's
// package as files; index builds the module index of a release of modules; diff compares a new version of a module with the published ones;
// and open writes the open views of a release of modules for the page of samples of canvas, all by
// the library of this module.
//
// Every command exits with 0 when it did what was asked, 1 when the format refuses its input, with
// the ID of each rule broken, and 2 when it could not do its work: a call it does not take, a file it
// could not read or write, or a stop by a signal. It reads and writes only the files it is given, and
// never the network.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"github.com/altnovatrail/module-kit/module"
	"github.com/altnovatrail/module-kit/picture"
	"github.com/altnovatrail/module-kit/verdict"
)

// version is the release a build comes from: the release's own version, which release-files
// sets at link time, or dev, which currentVersion replaces by the version of the module the
// binary was built from, when there is one.
var version = "dev"

// The exit statuses, one meaning for every command.
const (
	statusAccepted = 0
	statusRefused  = 1
	statusFailed   = 2
)

const usage = `usage: module-kit check <module>
       module-kit check-course <course>
       module-kit build <module> <folder>
       module-kit index (--previous <module-index.json> | --first) --tag vX.Y.Z
           (--withdrawals <withdrawals.yaml> | --no-withdrawals)
           (--withdrawn-tasks <withdrawn-tasks.yaml> | --no-withdrawn-tasks) (--courses <folder> | --no-courses)
           (--withdrawn-bundles <withdrawn-bundles.json> | --no-withdrawn-bundles) --out <file> <package>...
       module-kit diff [--json] (--index <module-index.json> | --first) [--published <package>]... <module>
       module-kit open --index <module-index.json> --latest <module-index.json>
           --seed N [--seed N]... --out <folder> <package>...
       module-kit --version
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}

// run carries out a command line with ctx, which a signal makes done, and returns its exit status.
// --version tells the release, and the version of Unicode that the normalization of the check kinds
// follows, which the format leaves to the release.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintf(stdout, "module-kit %s\nUnicode %s\n", currentVersion(), verdict.UnicodeVersion)
		return statusAccepted
	}
	for _, c := range commands {
		if len(args) == 0 || args[0] != c.name {
			continue
		}
		status, err := c.run(ctx, args[1:], stdout)
		if err == nil {
			return status
		}
		var wrong *usageError
		if !errors.As(err, &wrong) {
			fmt.Fprintf(stderr, "module-kit %s: %v\n", c.name, err)
			return statusFailed
		}
		if wrong.err != nil {
			fmt.Fprintf(stderr, "module-kit %s: %v\n", c.name, wrong.err)
		}
		break
	}
	fmt.Fprint(stderr, usage)
	return statusFailed
}

// A command is one command of the CLI, by the name that is the first argument of its line. It is
// given the rest of the line and writes its report to stdout. It returns its exit status, or an
// error when it could not do its work: then run writes the error to stderr after the command's
// name, and the usage too when the error is a line the command does not take, and exits 2.
type command struct {
	name string
	run  func(ctx context.Context, args []string, stdout io.Writer) (int, error)
}

var commands = []command{
	{"check", check},
	{"check-course", checkCourse},
	{"build", build},
	{"index", index},
	{"diff", diff},
	{"open", openViews},
}

// check checks the module whose folder is the one argument and writes its report to stdout: a line
// for each breach, its place from the folder, the ID of its rule and what breaks it, in the order
// of their places; then a line for each warning, which refuses nothing: those of the texts of the
// whole module that hold a number, in the order of their places, and then those of the pictures;
// and a last line that says whether the format accepts the module. The warnings change no exit
// status.
func check(ctx context.Context, args []string, stdout io.Writer) (int, error) {
	if len(args) != 1 {
		return statusFailed, usageOf(nil)
	}
	dir := args[0]
	fsys, err := moduleFolder(dir)
	if err != nil {
		return statusFailed, err
	}
	report, err := module.Check(ctx, fsys)
	if err != nil {
		return statusFailed, err
	}
	pictures, err := picture.Warnings(ctx, fsys)
	if err != nil {
		return statusFailed, err
	}
	warnings := warningLines(dir, report.Warnings, pictures)
	if len(report.Breaches) > 0 {
		writeReport(stdout, dir, report, warnings)
		return statusRefused, nil
	}
	for _, line := range warnings {
		fmt.Fprintln(stdout, line)
	}
	fmt.Fprintf(stdout, "%s: the module breaks no rule of the format %s\n", dir, module.FormatVersion)
	return statusAccepted, nil
}

func warningLines(dir string, texts []module.Warning, pictures []picture.Warning) []string {
	var lines []string
	for _, warning := range texts {
		warning.Path = slashed(dir, warning.Path)
		lines = append(lines, warning.String())
	}
	for _, warning := range pictures {
		warning.Path = slashed(dir, warning.Path)
		lines = append(lines, warning.String())
	}
	return lines
}

func slashed(dir, name string) string {
	return filepath.ToSlash(filepath.Join(dir, filepath.FromSlash(name)))
}

func moduleFolder(dir string) (fs.FS, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is no folder: a module is the folder of its files", dir)
	}
	return os.DirFS(dir), nil
}

// writeReport writes the report of a refused module, the same for check, build and diff: the
// breaches, each with its path from dir as the command line gave it, then the lines of the
// warnings, and a last line that counts the breaches. A breach of the module's folder itself has
// the path dir. Only check writes warnings: build and diff give none.
func writeReport(w io.Writer, dir string, report module.Report, warnings []string) {
	for _, b := range report.Breaches {
		b.Path = slashed(dir, b.Path)
		fmt.Fprintln(w, b)
	}
	for _, line := range warnings {
		fmt.Fprintln(w, line)
	}
	noun := "breaches"
	if len(report.Breaches) == 1 {
		noun = "breach"
	}
	fmt.Fprintf(w, "%s: the format %s refuses the module: %d %s\n", dir, module.FormatVersion, len(report.Breaches), noun)
}

// currentVersion is version when a release set it. Otherwise it is the version of the module the
// binary was built from, as go install module-kit/cmd/module-kit@v0.1.0 records it, and dev when
// there is none: a build from a checkout without git, or one that records (devel).
func currentVersion() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return version
	}
	return info.Main.Version
}
