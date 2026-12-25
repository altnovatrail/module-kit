package moduleindex

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/course"
	"github.com/altnovatrail/module-kit/internal/canonical"
	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/semver"
	"github.com/altnovatrail/module-kit/module"
	"github.com/altnovatrail/module-kit/modulepackage"
)

// File is the name of the module index among the files of a release of modules.
const File = "module-index.json"

// The rules of the module index, which refuse to build an index rather than a module.
const (
	RuleEntriesKept      = "module-index.entries-kept"
	RuleOnePackage       = "module-index.one-package"
	RuleKnownWithdrawals = "module-index.known-withdrawals"
	RuleVersionAbove     = "module-index.version-above"
	RuleOneCourse        = "module-index.one-course"
	RuleCourseVersion    = "module-index.course-version-above"
	RuleCourseModules    = "module-index.course-modules"
	RuleCourseID         = "module-index.course-id"
	RuleCourseLanguages  = "module-index.course-languages"
)

// Rules lists the rules of the module index, in the order the format lists them.
var Rules = []string{RuleEntriesKept, RuleOnePackage, RuleKnownWithdrawals, RuleVersionAbove, RuleOneCourse, RuleCourseVersion,
	RuleCourseModules, RuleCourseID, RuleBundlesNotWithdrawn, RuleCourseLanguages, RuleTasksNotWithdrawn}

// The reasons Build builds no index other than the rules of the index, which its error wraps.
var (
	// ErrPrevious is a previous index that cannot be read: one built by a later format version than
	// module-kit reads, or one that is not what a build writes — the canonical text of a value valid
	// against the schema of the module index of the version module-kit reads, with teaches in order
	// —, or none where the release is not the first, or one where it is. Such a release fails: it does
	// not start a new index.
	ErrPrevious = errors.New("the previous index cannot be read")
	// ErrRelease is a release of which no index can be built: a tag that is not one of a release of
	// modules, withdrawals not in the form of $defs/withdrawals or $defs/task_withdrawals, a package
	// that package modulepackage did not build or read, a course that package course does not accept,
	// or no version at all to name, or a version that pins a widget bundle with no list of withdrawn
	// bundles.
	ErrRelease = errors.New("not a release whose index can be built")
)

// A Release is what a release of modules gives the build of its index: the index of the release
// before it, its own packages and course files, its tag and its withdrawals, of versions and of
// tasks.
type Release struct {
	// Previous is the index of the release before, module-index.json as that release holds it,
	// byte for byte. The first release of modules has none, and says so by First: an empty
	// Previous is no index, so a file that could not be read does not start a new one.
	Previous []byte
	First    bool
	// Tag is the tag of the release, vX.Y.Z, which each new entry names.
	Tag formatv0.Release
	// Packages are the packages of the release, as package modulepackage built or read them: one of
	// every module the release holds, since a module it builds none of has left modules. A package of
	// a version that the previous index names keeps its entry.
	Packages []*modulepackage.Package
	// Withdrawals are the versions that the release withdraws from publication, by module ID and
	// version, each with its reason, as $defs/withdrawals of module-index.schema.json gives them.
	// A release that withdraws none has nil.
	Withdrawals formatv0.Withdrawals
	// WithdrawnTasks are the tasks that the release withdraws while their versions stay, by module
	// ID, version and task ID, each with its reason, as $defs/task_withdrawals of
	// module-index.schema.json gives them. A release that withdraws none has nil.
	WithdrawnTasks formatv0.TaskWithdrawals
	// Courses are the course files of the release, each as package course reads it: the value of
	// the file, with no default filled in: one of every course the release publishes, since a course
	// it holds no file of leaves the index. A course file of a version that the previous index names
	// keeps its entry.
	Courses []formatv0.Course
	// WithdrawnBundles is the list of withdrawn bundles of the release of widgets that the modules
	// pin, as ReadWithdrawnBundles reads it: nil when the build is given none, which a release
	// whose index names no version that pins a widget bundle may be.
	WithdrawnBundles *WithdrawnBundles
}

// A Breach is a rule of the module index that the build of a release breaks, at the version of a
// module or of a course that breaks it, with what is wrong: Module is then the ID of the module or
// of the course.
type Breach struct {
	Rule    string
	Module  formatv0.ModuleID
	Version formatv0.ModuleVersion
	Message string
}

func (b Breach) String() string {
	return fmt.Sprintf("%s: %s %s: %s", b.Rule, b.Module, b.Version, b.Message)
}

// A Refusal is why Build builds no index: the release breaks rules of the module index, and it
// names every breach.
type Refusal struct {
	Breaches []Breach
}

func (r *Refusal) Error() string {
	lines := make([]string, len(r.Breaches))
	for i, b := range r.Breaches {
		lines[i] = b.String()
	}
	return "moduleindex: the release breaks the rules of the module index, so it has no index:\n" + strings.Join(lines, "\n")
}

// Build builds the module index of a release by the format version module-kit reads, FormatVersion
// of package module, and gives its file, module-index.json: the canonical text of the index. Every
// entry of the previous index of a module that the release builds a package of stands in the new
// one as it was, and a module it builds none of has left modules, its entries with it; a package of
// a version that the previous index names keeps that entry, its release among it; every other
// package gets a new entry, which names the release's tag; the courses go the same way, every
// course entry of the previous index of a course that the release holds a file of kept, the others
// gone, and a course file of a version that it does not name given a new entry; the release's
// withdrawals are marked, of versions and of tasks, and no new version may hold a withdrawn task;
// and last, the withdrawn bundles are carried to every entry not withdrawn that pins one.
//
// A release that breaks a rule of the index gives a *Refusal, with every breach in the order of the
// module or course, the version and the rule; the build is refused, rather than an index built without what
// breaks the rule. Any other error wraps ErrPrevious or ErrRelease, and comes before a refusal: the
// rules are read only on a release whose previous index, tag, withdrawals, packages and courses are
// in their forms.
func Build(r Release) ([]byte, error) {
	previous, err := readPrevious(r)
	if err != nil {
		return nil, err
	}
	if errs := schema.Validate("module-index.schema.json#/$defs/release", string(r.Tag)); len(errs) > 0 {
		return nil, fmt.Errorf("moduleindex: the tag %q is not one of a release of modules, vX.Y.Z: %w", r.Tag, ErrRelease)
	}
	if r.Withdrawals != nil {
		if errs := schema.Validate("module-index.schema.json#/$defs/withdrawals", schema.ValueOf(r.Withdrawals)); len(errs) > 0 {
			return nil, fmt.Errorf("moduleindex: the withdrawals are not in the form of $defs/withdrawals: %s: %w", errs[0], ErrRelease)
		}
	}
	if r.WithdrawnTasks != nil {
		if errs := schema.Validate("module-index.schema.json#/$defs/task_withdrawals", schema.ValueOf(r.WithdrawnTasks)); len(errs) > 0 {
			return nil, fmt.Errorf("moduleindex: the withdrawals of tasks are not in the form of $defs/task_withdrawals: %s: %w", errs[0], ErrRelease)
		}
	}
	packages, err := released(r.Packages, r.Tag)
	if err != nil {
		return nil, err
	}
	courses, err := releasedCourses(r.Courses)
	if err != nil {
		return nil, err
	}
	modules := held(previous.Modules, func(yield func(formatv0.ModuleID)) {
		for _, p := range packages {
			yield(p.id)
		}
	})
	// The versions of each module that the previous index names, withdrawn ones too, which a new
	// version stands above. Its versions passed its schema, so each is in the form X.Y.Z.
	published := map[formatv0.ModuleID][]semver.Version{}
	for id, versions := range modules {
		for v := range versions {
			published[id] = append(published[id], mustParse(v))
		}
	}
	var breaches []Breach
	var fresh []releasedPackage
	// The digest of each version that a package of the release gives.
	built := map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Digest{}
	for _, p := range packages {
		id, version, digest := p.id, p.version, p.entry.PackageDigest
		at := Breach{Module: id, Version: version}
		if other, seen := built[id][version]; seen {
			if other != digest {
				breaches = append(breaches, at.breaks(RuleOnePackage, "the release builds two packages of it, %s and %s: a version has one package", other, digest))
			}
			continue
		}
		if built[id] == nil {
			built[id] = map[formatv0.ModuleVersion]formatv0.Digest{}
		}
		built[id][version] = digest
		if kept, ok := modules[id][version]; ok {
			if kept.PackageDigest != digest {
				breaches = append(breaches, at.breaks(RuleOnePackage, "the previous index names its package %s, and the release builds %s: a version is published once", kept.PackageDigest, digest))
			}
			continue
		}
		// The comparison of versions asks the same of a new version, and so the index catches a
		// release whose CI did not compare them. The entry stands even so, so that a withdrawal of
		// it breaks no other rule.
		var above []semver.Version
		for _, v := range published[id] {
			if v.Compare(p.parsed) > 0 {
				above = append(above, v)
			}
		}
		if len(above) > 0 {
			slices.SortFunc(above, semver.Version.Compare)
			breaches = append(breaches, at.breaks(RuleVersionAbove, "it is new in the release, and the previous index names %s above it: a new version stands above every published one, withdrawn ones too", joined(above)))
		}
		if modules[id] == nil {
			modules[id] = map[formatv0.ModuleVersion]formatv0.Entry{}
		}
		modules[id][version] = p.entry
		fresh = append(fresh, p)
	}
	courseEntries := held(previous.Courses, func(yield func(formatv0.ModuleID)) {
		for _, c := range courses {
			yield(c.course.ID)
		}
	})
	breaches = append(breaches, addCourses(courseEntries, courses, r.Tag)...)
	breaches = append(breaches, againstModules(courseEntries, modules)...)
	breaches = append(breaches, courseLanguages(courses, packages)...)
	breaches = append(breaches, withdraw(modules, r.Withdrawals)...)
	breaches = append(breaches, withdrawTasks(modules, packages, r.WithdrawnTasks)...)
	// Once this release's own withdrawals are marked, which count for its new versions too.
	for _, p := range fresh {
		if breach, ok := holdsWithdrawn(formatv0.ModuleIndex{Modules: modules}, p); ok {
			breaches = append(breaches, breach)
		}
	}
	carried, err := carryBundles(modules, fresh, r.WithdrawnBundles)
	if err != nil {
		return nil, err
	}
	breaches = append(breaches, carried...)
	if len(breaches) > 0 {
		slices.SortFunc(breaches, func(a, b Breach) int {
			return cmp.Or(strings.Compare(string(a.Module), string(b.Module)), mustParse(a.Version).Compare(mustParse(b.Version)),
				strings.Compare(a.Rule, b.Rule), strings.Compare(a.Message, b.Message))
		})
		return nil, &Refusal{Breaches: breaches}
	}
	if len(modules) == 0 {
		return nil, fmt.Errorf("moduleindex: the release builds no package, and an index names at least one version: %w", ErrRelease)
	}
	index := formatv0.ModuleIndex{ModuleFormatVersion: module.FormatVersion, Modules: modules}
	if len(courseEntries) > 0 {
		index.Courses = courseEntries
	}
	text, err := canonical.Text(schema.ValueOf(index))
	if err != nil {
		// The index holds strings alone.
		panic(fmt.Sprintf("moduleindex: the canonical text of an index: %v", err))
	}
	return text, nil
}

// held gives the entries of before under the IDs that each yields, each as it was, and drops the
// others: a module or a course that the release does not hold has left modules. It is never nil.
func held[E any](before map[formatv0.ModuleID]map[formatv0.ModuleVersion]E, each func(yield func(formatv0.ModuleID))) map[formatv0.ModuleID]map[formatv0.ModuleVersion]E {
	out := map[formatv0.ModuleID]map[formatv0.ModuleVersion]E{}
	each(func(id formatv0.ModuleID) {
		if versions, ok := before[id]; ok {
			out[id] = versions
		}
	})
	return out
}

// readPrevious reads the index of the release before, or gives an empty one to the first release.
// The build keeps every entry as it was in an index of its own version, which its schema accepts,
// so a previous index that this schema refuses — such as one with a member or a reason that a later
// version adds — cannot be read, and nor can one built by a later version of the format, which a
// release of modules gives only when its CLI went back to an older module-kit. What can be read is
// what a build writes: the canonical text, with teaches in order.
func readPrevious(r Release) (formatv0.ModuleIndex, error) {
	switch {
	case r.First && len(r.Previous) > 0:
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the release is the first, and it is given a previous index: %w", ErrPrevious)
	case r.First:
		return formatv0.ModuleIndex{Modules: map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry{}}, nil
	case len(r.Previous) == 0:
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the release is given no previous index, and it is not the first: %w", ErrPrevious)
	}
	value, err := canonical.Parse(r.Previous)
	if err != nil {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the previous index is no JSON text: %v: %w", err, ErrPrevious)
	}
	// The format version first, at the place every version keeps, so that an index of a later
	// version is refused by it rather than by what the version added.
	root, _ := value.(map[string]any)
	if v, ok := root[versionField].(string); ok && module.NewerFormat(v) {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the previous index was built by the format version %s, newer than %s, which module-kit reads: %w",
			v, module.FormatVersion, ErrPrevious)
	}
	if errs := schema.Validate("module-index.schema.json", value); len(errs) > 0 {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the previous index is not valid against module-index.schema.json of the format %s: %s: %w",
			module.FormatVersion, errs[0], ErrPrevious)
	}
	if text, err := canonical.Text(value); err != nil || !bytes.Equal(text, r.Previous) {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the previous index is not the canonical text of its value: %w", ErrPrevious)
	}
	index, err := schema.Decode[formatv0.ModuleIndex](value)
	if err != nil {
		panic(fmt.Sprintf("moduleindex: an index its schema accepts: %v", err))
	}
	for id, versions := range index.Modules {
		for version, entry := range versions {
			// The schema holds the items unique, so in order is strictly ascending.
			if !slices.IsSorted(entry.Bundles) {
				return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: in the previous index, the bundles of %s %s are not in the order of their code units: %w",
					id, version, ErrPrevious)
			}
			if !slices.IsSorted(entry.Teaches) {
				return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: in the previous index, the teaches of %s %s are not in the order of the code units of their IDs: %w",
					id, version, ErrPrevious)
			}
		}
	}
	for id, versions := range index.Courses {
		for version, entry := range versions {
			if c := entry.Course; c.ID != id || c.Version != version || c.ModuleFormatVersion != entry.ModuleFormatVersion {
				return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: in the previous index, the entry of the course %s %s holds the course %s %s of the format %s, and names the format %s: %w",
					id, version, c.ID, c.Version, c.ModuleFormatVersion, entry.ModuleFormatVersion, ErrPrevious)
			}
		}
	}
	return index, nil
}

type releasedPackage struct {
	id      formatv0.ModuleID
	version formatv0.ModuleVersion
	parsed  semver.Version
	entry   formatv0.Entry
	// The tasks of its module, templates among them.
	tasks map[formatv0.TaskID]formatv0.Task
	// The languages of its module: its explanation language and those of its translations.
	languages []formatv0.LanguageTag
}

// released reads the packages of a release, each as package modulepackage builds or reads one: a
// package of the format version module-kit reads, whose module ID, version and entry are in their
// forms. It gives them in the order of their module IDs, versions and digests, so that the build and
// its breaches do not depend on the order they come in.
func released(packages []*modulepackage.Package, tag formatv0.Release) ([]releasedPackage, error) {
	out := make([]releasedPackage, 0, len(packages))
	for _, pkg := range packages {
		if pkg == nil {
			return nil, fmt.Errorf("moduleindex: a package of the release is nil: %w", ErrRelease)
		}
		languages := pkg.View.Manifest.Languages
		p := releasedPackage{id: pkg.Inventory.ID, version: pkg.Inventory.Version, entry: entryOf(pkg, tag), tasks: pkg.View.Tasks,
			languages: append([]formatv0.LanguageTag{languages.Explanation}, languages.Translations...)}
		parsed, err := semver.Parse(string(pkg.Inventory.Version))
		bad := append(schema.Validate("common.schema.json#/$defs/module_id", string(pkg.Inventory.ID)),
			schema.Validate("module-index.schema.json#/$defs/entry", schema.ValueOf(p.entry))...)
		if err != nil || len(bad) > 0 || !module.ReadsFormat(string(pkg.Inventory.ModuleFormatVersion)) {
			return nil, fmt.Errorf("moduleindex: %s %s of the format %s is no package that package modulepackage builds or reads: %w",
				pkg.Inventory.ID, pkg.Inventory.Version, pkg.Inventory.ModuleFormatVersion, ErrRelease)
		}
		p.parsed = parsed
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b releasedPackage) int {
		return cmp.Or(strings.Compare(string(a.id), string(b.id)), a.parsed.Compare(b.parsed),
			strings.Compare(string(a.entry.PackageDigest), string(b.entry.PackageDigest)))
	})
	return out, nil
}

// A releasedCourse is a course file of a release, with its version parsed and the canonical text of
// its value, by which two files of one version are the same course.
type releasedCourse struct {
	course formatv0.Course
	parsed semver.Version
	text   []byte
}

// releasedCourses reads the course files of a release, each a course that package course accepts:
// valid against its schema, of the format version module-kit reads, and breaking no rule of a
// course. It gives them in the order of their IDs, versions and texts, so that the build and its
// breaches do not depend on the order they come in.
func releasedCourses(courses []formatv0.Course) ([]releasedCourse, error) {
	out := make([]releasedCourse, 0, len(courses))
	for _, c := range courses {
		value := schema.ValueOf(c)
		parsed, err := semver.Parse(string(c.Version))
		if err != nil || len(schema.Validate("course.schema.json", value)) > 0 || !module.ReadsFormat(string(c.ModuleFormatVersion)) ||
			len(course.Breaches(c)) > 0 {
			return nil, fmt.Errorf("moduleindex: the course %s %s of the format %s is no course that package course accepts: %w",
				c.ID, c.Version, c.ModuleFormatVersion, ErrRelease)
		}
		text, err := canonical.Text(value)
		if err != nil {
			// A course holds strings, integers and booleans alone.
			panic(fmt.Sprintf("moduleindex: the canonical text of a course: %v", err))
		}
		out = append(out, releasedCourse{course: c, parsed: parsed, text: text})
	}
	slices.SortFunc(out, func(a, b releasedCourse) int {
		return cmp.Or(strings.Compare(string(a.course.ID), string(b.course.ID)), a.parsed.Compare(b.parsed), bytes.Compare(a.text, b.text))
	})
	return out, nil
}

// addCourses puts the course files of a release into the course entries of the index, entries,
// which holds those of the previous index, and gives the breaches: two files of one version that
// differ, or a file that differs from the entry of its version (module-index.one-course), and a new
// version below a published one (module-index.course-version-above). A file of a version that the
// previous index names keeps that entry, its release among it; every other one gets a new entry,
// which names the release's tag.
func addCourses(entries map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.CourseEntry, courses []releasedCourse, tag formatv0.Release) []Breach {
	// The versions of each course that the previous index names, which a new version stands above.
	published := map[formatv0.ModuleID][]semver.Version{}
	for id, versions := range entries {
		for v := range versions {
			published[id] = append(published[id], mustParse(v))
		}
	}
	var breaches []Breach
	// The text of each version that a course file of the release gives.
	given := map[formatv0.ModuleID]map[formatv0.ModuleVersion][]byte{}
	for _, rc := range courses {
		c := rc.course
		at := Breach{Module: c.ID, Version: c.Version}
		if other, seen := given[c.ID][c.Version]; seen {
			if !bytes.Equal(other, rc.text) {
				breaches = append(breaches, at.breaks(RuleOneCourse, "the release has two course files of it, and they differ: a version of a course has one value"))
			}
			continue
		}
		if given[c.ID] == nil {
			given[c.ID] = map[formatv0.ModuleVersion][]byte{}
		}
		given[c.ID][c.Version] = rc.text
		if kept, ok := entries[c.ID][c.Version]; ok {
			if text, _ := canonical.Text(schema.ValueOf(kept.Course)); !bytes.Equal(text, rc.text) {
				breaches = append(breaches, at.breaks(RuleOneCourse, "the previous index names it, and the release's course file of it differs: a version of a course is published once"))
			}
			continue
		}
		var above []semver.Version
		for _, v := range published[c.ID] {
			if v.Compare(rc.parsed) > 0 {
				above = append(above, v)
			}
		}
		if len(above) > 0 {
			slices.SortFunc(above, semver.Version.Compare)
			breaches = append(breaches, at.breaks(RuleCourseVersion, "it is new in the release, and the previous index names %s above it: a new version of a course stands above every published one", joined(above)))
		}
		if entries[c.ID] == nil {
			entries[c.ID] = map[formatv0.ModuleVersion]formatv0.CourseEntry{}
		}
		entries[c.ID][c.Version] = formatv0.CourseEntry{ModuleFormatVersion: c.ModuleFormatVersion, Release: tag, Course: c}
	}
	return breaches
}

// againstModules gives what the course entries of a new index break against its modules: a course
// with the ID of a module (module-index.course-id), and a grade whose module the index does not name
// at any version (module-index.course-modules).
func againstModules(entries map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.CourseEntry, modules map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry) []Breach {
	var breaches []Breach
	for id, versions := range entries {
		for version, entry := range versions {
			at := Breach{Module: id, Version: version}
			if _, ok := modules[id]; ok {
				breaches = append(breaches, at.breaks(RuleCourseID, "%s is the ID of a module that the index names too: a reader given an ID finds a module or a course, never both", id))
			}
			for _, g := range entry.Course.Grades {
				if _, ok := modules[g.Module]; !ok {
					breaches = append(breaches, at.breaks(RuleCourseModules, "grade %d names the module %s, which the index does not name", g.Grade, g.Module))
				}
			}
		}
	}
	return breaches
}

func entryOf(pkg *modulepackage.Package, tag formatv0.Release) formatv0.Entry {
	return formatv0.Entry{
		ModuleFormatVersion: pkg.Inventory.ModuleFormatVersion,
		PackageDigest:       pkg.Digest,
		Release:             tag,
		Teaches:             teachesOf(pkg.View),
		Bundles:             bundlesOf(pkg),
	}
}

// teachesOf gives the anchor skills that the teaches of a skill of a canonical view's skill graph
// names, each once, in the order of the UTF-16 code units of their IDs; nil when it names none.
func teachesOf(view formatv0.CanonicalView) []formatv0.AnchorSkillID {
	if view.SkillGraph == nil {
		return nil
	}
	var teaches []formatv0.AnchorSkillID
	for _, skill := range view.SkillGraph.Skills {
		for _, anchor := range skill.Teaches {
			teaches = append(teaches, formatv0.AnchorSkillID(anchor))
		}
	}
	// The ID of an anchor skill is ASCII, core. and a name in kebab-case, so the order of its bytes
	// is the order of its UTF-16 code units.
	slices.Sort(teaches)
	return slices.Compact(teaches)
}

// withdraw marks the withdrawals of a release in the entries of its index, and gives the breaches:
// a withdrawal of a version that the index does not name, and one for another reason than the
// version is withdrawn for already. A withdrawal for the same reason changes nothing.
func withdraw(modules map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry, withdrawals formatv0.Withdrawals) []Breach {
	var breaches []Breach
	for id, versions := range withdrawals {
		for version, reason := range versions {
			at := Breach{Module: id, Version: version}
			entry, ok := modules[id][version]
			switch {
			case !ok:
				breaches = append(breaches, at.breaks(RuleKnownWithdrawals, "the release withdraws it for %s, and the index names no such version", reason))
			case entry.Withdrawn == nil:
				entry.Withdrawn = &reason
				modules[id][version] = entry
			case *entry.Withdrawn != reason:
				breaches = append(breaches, at.breaks(RuleEntriesKept, "it is withdrawn for %s, and the release withdraws it for %s: a withdrawal keeps its reason", *entry.Withdrawn, reason))
			}
		}
	}
	return breaches
}

func (b Breach) breaks(rule, format string, args ...any) Breach {
	b.Rule, b.Message = rule, fmt.Sprintf(format, args...)
	return b
}

// mustParse reads a version of a module that a schema or released has held to the form X.Y.Z; one
// not in it is a fault of module-kit.
func mustParse(v formatv0.ModuleVersion) semver.Version {
	parsed, err := semver.Parse(string(v))
	if err != nil {
		panic(fmt.Sprintf("moduleindex: a version the build holds to its form: %v", err))
	}
	return parsed
}

func joined(versions []semver.Version) string {
	words := make([]string, len(versions))
	for i, v := range versions {
		words[i] = v.String()
	}
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// courseLanguages gives what the course files of a release break against its packages: a language
// of a course — its explanation language or a translation's — that the module of one of its grades
// lacks in the newest version the release builds of it (module-index.course-languages), since a
// course's card stands over one grade at a time and speaks its language. A grade's module that the
// release does not build is module-index.course-modules' to refuse, or a module a previous release
// published, which the release builds again whole. packages are in the order of their versions.
func courseLanguages(courses []releasedCourse, packages []releasedPackage) []Breach {
	newest := map[formatv0.ModuleID]releasedPackage{}
	for _, p := range packages {
		newest[p.id] = p
	}
	var breaches []Breach
	seen := map[string]bool{}
	for _, rc := range courses {
		c := rc.course
		// Two files of one version are one course, or module-index.one-course refuses them.
		if key := string(c.ID) + " " + string(c.Version); seen[key] {
			continue
		} else {
			seen[key] = true
		}
		at := Breach{Module: c.ID, Version: c.Version}
		languages := append([]formatv0.LanguageTag{c.Languages.Explanation}, slices.Sorted(maps.Keys(c.Translations))...)
		for _, g := range c.Grades {
			p, ok := newest[g.Module]
			if !ok {
				continue
			}
			for _, language := range languages {
				if !slices.Contains(p.languages, language) {
					breaches = append(breaches, at.breaks(RuleCourseLanguages, "it speaks %s, and %s %s, the module of grade %d, has no text in it: a course speaks the languages of its grades",
						language, g.Module, p.version, g.Grade))
				}
			}
		}
	}
	return breaches
}
