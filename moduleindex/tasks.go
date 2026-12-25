package moduleindex

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/semver"
	"github.com/altnovatrail/module-kit/modulepackage"
)

// RuleTasksNotWithdrawn is the rule of the module index that a new version of a module breaks when it
// holds a task that the index names withdrawn, at whichever version of the module.
const RuleTasksNotWithdrawn = "module-index.tasks-not-withdrawn"

// WithdrawnTasks gives the tasks of the module id that no version of it gives any more: every task
// that an entry of the module names withdrawn, whatever the version, its format version and whether
// the version is withdrawn itself, with the reason; nil when there is none. A task is withdrawn
// whatever its reason, one that a later version of the format adds among them. Of a task that
// several versions name for different reasons, the reason is that of the newest of them.
//
// This is the question of giving a task. That of the evidence of finished attempts is of one
// version, and its answer is the member WithdrawnTasks of the version's entry: the evidence no longer
// counts on the versions that name the task for wrong_key, and stands on the others.
func WithdrawnTasks(index formatv0.ModuleIndex, id formatv0.ModuleID) formatv0.WithdrawnTasks {
	var tasks formatv0.WithdrawnTasks
	versions := index.Modules[id]
	// Oldest first, so that the newest has the last word. A version not in the form X.Y.Z, which no
	// index that Read or Build gives names, stands below every other: its tasks are withdrawn too.
	for _, version := range slices.SortedFunc(maps.Keys(versions), func(a, b formatv0.ModuleVersion) int {
		x, _ := semver.Parse(string(a))
		y, _ := semver.Parse(string(b))
		return cmp.Or(x.Compare(y), strings.Compare(string(a), string(b)))
	}) {
		for task, reason := range versions[version].WithdrawnTasks {
			if tasks == nil {
				tasks = formatv0.WithdrawnTasks{}
			}
			tasks[task] = reason
		}
	}
	return tasks
}

// HoldsWithdrawn gives the breach of module-index.tasks-not-withdrawn that pkg makes as a new version
// of its module: it holds tasks that the index names withdrawn. ok is false when it holds none. It
// does not look at whether the index names the version of pkg already: a published version, whose
// entry is kept, breaks no rule by a task withdrawn since.
func HoldsWithdrawn(index formatv0.ModuleIndex, pkg *modulepackage.Package) (breach Breach, ok bool) {
	return holdsWithdrawn(index, releasedPackage{id: pkg.Inventory.ID, version: pkg.Inventory.Version, tasks: pkg.View.Tasks})
}

func holdsWithdrawn(index formatv0.ModuleIndex, p releasedPackage) (Breach, bool) {
	var held []string
	for task := range WithdrawnTasks(index, p.id) {
		if _, ok := p.tasks[task]; ok {
			held = append(held, string(task))
		}
	}
	if len(held) == 0 {
		return Breach{}, false
	}
	slices.Sort(held)
	return Breach{Module: p.id, Version: p.version}.breaks(RuleTasksNotWithdrawn,
		"it is a new version, and holds the withdrawn %s %s: a mended task takes a new ID", plural(len(held), "task", "tasks"), strings.Join(held, ", ")), true
}

// withdrawTasks marks the withdrawals of tasks of a release in the entries of its index, and gives
// the breaches: a withdrawal at a version that the index does not name, one of a task that the
// package of the version does not hold, where the release builds that package, and one for another
// reason than the task is withdrawn for already. A withdrawal for the same reason changes nothing.
// packages are those of the release: of a version it builds no package of, the build cannot tell
// which tasks it holds.
func withdrawTasks(modules map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry, packages []releasedPackage, withdrawals formatv0.TaskWithdrawals) []Breach {
	var breaches []Breach
	for id, versions := range withdrawals {
		for version, tasks := range versions {
			at := Breach{Module: id, Version: version}
			entry, ok := modules[id][version]
			if !ok {
				breaches = append(breaches, at.breaks(RuleKnownWithdrawals, "the release withdraws tasks of it, and the index names no such version"))
				continue
			}
			var built *releasedPackage
			if i := slices.IndexFunc(packages, func(p releasedPackage) bool {
				return p.id == id && p.version == version && p.entry.PackageDigest == entry.PackageDigest
			}); i >= 0 {
				built = &packages[i]
			}
			// A map of its own, so that nothing the caller holds changes.
			marked := formatv0.WithdrawnTasks{}
			maps.Copy(marked, entry.WithdrawnTasks)
			breaches = append(breaches, markTasks(marked, at, built, tasks)...)
			if len(marked) > 0 {
				entry.WithdrawnTasks = marked
				modules[id][version] = entry
			}
		}
	}
	return breaches
}

// markTasks adds to marked, the withdrawn tasks of the version that at names, those the release
// withdraws there, and gives the breaches. built is the version's package, nil when the release
// builds none of it.
func markTasks(marked formatv0.WithdrawnTasks, at Breach, built *releasedPackage, tasks formatv0.WithdrawnTasks) []Breach {
	var breaches []Breach
	for task, reason := range tasks {
		if built != nil {
			if _, holds := built.tasks[task]; !holds {
				breaches = append(breaches, at.breaks(RuleKnownWithdrawals, "the release withdraws its task %s for %s, and it holds no such task", task, reason))
				continue
			}
		}
		before, withdrawn := marked[task]
		switch {
		case !withdrawn:
			marked[task] = reason
		case before != reason:
			breaches = append(breaches, at.breaks(RuleEntriesKept, "its task %s is withdrawn for %s, and the release withdraws it for %s: a withdrawal keeps its reason", task, before, reason))
		}
	}
	return breaches
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
