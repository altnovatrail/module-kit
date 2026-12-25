package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/module"
	"github.com/altnovatrail/module-kit/moduleindex"
	"github.com/altnovatrail/module-kit/modulepackage"
	"github.com/altnovatrail/module-kit/moduleversion"
)

// diff compares a new version of a module with every published version of it:
//
//	module-kit diff [--json] (--index <module-index.json> | --first) [--published <package folder>]... <module>
//
// <module> is the folder of a module, which diff checks and builds in memory, or a package as files
// that build wrote; manifest.yaml or inventory.json at its root tells which. --index is the index
// of the newest release of modules, which CI has checked by release-verify; the module's versions
// it names are the published ones, and a module it does not name has none. --first says that there
// is no index yet. A new version that holds a task the index names withdrawn is refused by
// module-index.tasks-not-withdrawn, the rule by which the build of the next index would refuse it.
// Each --published is a package as files, found by the digest of its inventory.json: the package of
// every version the index names is needed, and others are skipped. Exit 0 when the new version is
// accepted or the module has not changed, 1 when a rule refuses it — of the check of the module or
// of versions —, 2 when it cannot be compared.
func diff(ctx context.Context, args []string, stdout io.Writer) (int, error) {
	f := newFlags()
	asJSON := f.Bool("json", false, "")
	var indexFile optional
	f.Var(&indexFile, "index", "")
	first := f.Bool("first", false, "")
	var published repeated
	f.Var(&published, "published", "")
	if err := f.Parse(args); err != nil {
		return statusFailed, usageOf(err)
	}
	if err := oneOf(&indexFile, *first); err != nil || f.NArg() != 1 {
		return statusFailed, usageOf(err)
	}
	dir := f.Arg(0)
	next, report, err := newVersion(ctx, dir)
	if err != nil {
		return statusFailed, err
	}
	if next == nil {
		if *asJSON {
			return writeJSON(stdout, map[string]any{"check": breachesOf(dir, report)}, statusRefused)
		}
		writeReport(stdout, dir, report, nil)
		return statusRefused, nil
	}
	index, versions, err := indexedVersions(indexFile, next.Inventory.ID, published)
	if err != nil {
		return statusFailed, err
	}
	c, err := moduleversion.Compare(next, versions)
	if err != nil {
		return statusFailed, err
	}
	// A module as it was published keeps its entry, whatever has been withdrawn of it since.
	if !c.Unchanged {
		if b, held := moduleindex.HoldsWithdrawn(index, next); held {
			c.Breaches = append(c.Breaches, moduleversion.Breach{Rule: b.Rule, Message: b.Message})
		}
	}
	status := statusAccepted
	if c.Refused() {
		status = statusRefused
	}
	if *asJSON {
		return writeJSON(stdout, c, status)
	}
	fmt.Fprintln(stdout, c)
	return status, nil
}

// indexedVersions reads the index that indexFile names and the published versions of the module id
// it holds, from the package folders published; with no index there is neither.
func indexedVersions(indexFile optional, id formatv0.ModuleID, published []string) (formatv0.ModuleIndex, []moduleversion.Published, error) {
	if !indexFile.set {
		return formatv0.ModuleIndex{}, nil, nil
	}
	index, err := readIndex("the index", indexFile.value)
	if err != nil {
		return formatv0.ModuleIndex{}, nil, err
	}
	versions, err := publishedOf(index, id, published)
	return index, versions, err
}

// newVersion reads the new version of a module from dir: a package as files when inventory.json
// stands at its root, read by the chain of digests without device/, which the comparison reads by
// its listing; otherwise the folder of a module, checked and built in memory. A module that its check
// refuses gives no package but its report.
func newVersion(ctx context.Context, dir string) (*modulepackage.Package, module.Report, error) {
	fsys, err := moduleFolder(dir)
	if err != nil {
		return nil, module.Report{}, err
	}
	if _, err := fs.Stat(fsys, modulepackage.InventoryFile); err == nil {
		pkg, err := readPackage(dir, false)
		return pkg, module.Report{}, err
	}
	if _, err := fs.Stat(fsys, "manifest.yaml"); err != nil {
		return nil, module.Report{}, fmt.Errorf("%s holds neither manifest.yaml nor %s: it is neither a module nor a package", dir, modulepackage.InventoryFile)
	}
	pkg, err := modulepackage.Build(ctx, fsys)
	var refusal *modulepackage.Refusal
	if errors.As(err, &refusal) {
		return nil, refusal.Report, nil
	}
	return pkg, module.Report{}, err
}

// A checkBreach is a breach of the check of a module as diff --json writes it.
type checkBreach struct {
	Rule    string `json:"rule,omitzero"`
	Keyword string `json:"keyword,omitzero"`
	Path    string `json:"path"`
	Line    int    `json:"line,omitzero"`
	Column  int    `json:"column,omitzero"`
	Pointer string `json:"pointer,omitzero"`
	Message string `json:"message"`
}

func breachesOf(dir string, report module.Report) []checkBreach {
	out := make([]checkBreach, len(report.Breaches))
	for i, b := range report.Breaches {
		out[i] = checkBreach{b.Rule, b.Keyword, slashed(dir, b.Path), b.Line, b.Column, b.Pointer, b.Message}
	}
	return out
}

func writeJSON(stdout io.Writer, v any, status int) (int, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return statusFailed, err
	}
	fmt.Fprintln(stdout, strings.TrimSpace(string(data)))
	return status, nil
}
