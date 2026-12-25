package moduleindex

import (
	"errors"
	"fmt"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/canonical"
	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/semver"
	"github.com/altnovatrail/module-kit/module"
)

// ErrNotIndex is a text that Read does not read as a module index: no JSON object, or one whose
// members at the places every version of the format keeps are not in their forms.
var ErrNotIndex = errors.New("no module index by the places every version of the format keeps")

// The members that keep their places and meanings in every version of the format: at the root of
// the index, in an entry of a module and in an entry of a course.
var (
	rootMembers        = []string{versionField, "modules", coursesField}
	entryMembers       = []string{versionField, "package_digest", "release", "teaches", "bundles", withdrawnField, withdrawnTasksField}
	courseEntryMembers = []string{versionField, "release", "course"}
)

const (
	versionField        = "module_format_version"
	withdrawnField      = "withdrawn"
	withdrawnTasksField = "withdrawn_tasks"
	coursesField        = "courses"
)

// Read reads a module index of any version of the format by the places that every version keeps,
// and not by the schema of its own version, which refuses what a later version adds:
// module_format_version, modules and courses at its root, module_format_version, package_digest,
// release, teaches, bundles, withdrawn and withdrawn_tasks in an entry of a module, and
// module_format_version, release and course in an entry of a course. A member at another place,
// which a later version may add, is not read. Those members keep their forms in every version too,
// so one that is not in its form is no index of any version, and Read gives ErrNotIndex. A version
// is withdrawn whatever its reason, and so is a task: Withdrawn and WithdrawnTasks hold the reasons
// as the index writes them, one that a later version adds among them.
//
// Read gives every entry of a module, of whatever format version, so that the comparison of
// versions sees every published version of a module. A pick of a version, Newest, skips an entry
// whose format version module-kit does not read, rather than refuse the index. An entry of a course
// whose format version module-kit does not read Read skips itself, since its course is written by
// rules module-kit does not know, and so does it with a course left with no entry: only the format
// version and the release of such an entry are held to their forms. Read checks no signature:
// the index was checked where it entered NovaTrail. Nor does it hold the text to the
// canonical text, which a later version may change; a name that stands twice in one object, which
// no build writes, counts by its last member.
func Read(data []byte) (formatv0.ModuleIndex, error) {
	value, err := canonical.Parse(data)
	if err != nil {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: no JSON text: %v: %w", err, ErrNotIndex)
	}
	root, ok := value.(map[string]any)
	if !ok {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the text is no JSON object: %w", ErrNotIndex)
	}
	kept := members(root, rootMembers)
	// The reason of each withdrawn version, which may be one that no schema module-kit has names:
	// the schema checks the kept members without it, and it comes back after.
	reasons := map[formatv0.ModuleID]map[formatv0.ModuleVersion]string{}
	var tasks []taskReasons
	if modules, ok := kept["modules"].(map[string]any); ok {
		for id, versions := range modules {
			versions, ok := versions.(map[string]any)
			if !ok {
				continue
			}
			for version, entry := range versions {
				entry, ok := entry.(map[string]any)
				if !ok {
					continue
				}
				e := members(entry, entryMembers)
				if w, ok := e[withdrawnField]; ok {
					reason, ok := w.(string)
					if !ok {
						return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: %s %s is withdrawn by %v, which is no reason: %w", id, version, w, ErrNotIndex)
					}
					delete(e, withdrawnField)
					if reasons[formatv0.ModuleID(id)] == nil {
						reasons[formatv0.ModuleID(id)] = map[formatv0.ModuleVersion]string{}
					}
					reasons[formatv0.ModuleID(id)][formatv0.ModuleVersion(version)] = reason
				}
				if withdrawn, ok := e[withdrawnTasksField].(map[string]any); ok {
					e[withdrawnTasksField] = knownReasons(withdrawn)
					tasks = append(tasks, taskReasons{formatv0.ModuleID(id), formatv0.ModuleVersion(version), withdrawn})
				}
				versions[version] = e
			}
		}
	}
	if err := readableCourses(kept); err != nil {
		return formatv0.ModuleIndex{}, err
	}
	if errs := schema.Validate("module-index.schema.json", kept); len(errs) > 0 {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: %s: %w", errs[0], ErrNotIndex)
	}
	index, err := schema.Decode[formatv0.ModuleIndex](kept)
	if err != nil {
		panic(fmt.Sprintf("moduleindex: an index its schema accepts: %v", err))
	}
	for id, versions := range reasons {
		for version, reason := range versions {
			entry := index.Modules[id][version]
			r := formatv0.WithdrawalReason(reason)
			entry.Withdrawn = &r
			index.Modules[id][version] = entry
		}
	}
	for _, t := range tasks {
		// The entry's map is the decoded one, of this index alone.
		withdrawn := index.Modules[t.id][t.version].WithdrawnTasks
		for task, reason := range t.reasons {
			withdrawn[formatv0.TaskID(task)] = formatv0.TaskWithdrawalReason(reason.(string))
		}
	}
	return index, nil
}

// taskReasons are the withdrawn tasks of a version of a module as an index writes them, each with
// its reason, a string once the schema has accepted what knownReasons gives.
type taskReasons struct {
	id      formatv0.ModuleID
	version formatv0.ModuleVersion
	reasons map[string]any
}

// knownReasons gives the withdrawn tasks with a reason that the schema knows in place of each that
// is a string, so that the schema holds the tasks to their form and leaves the reasons, one of which
// a later version may have added. A reason that is no string stays, for the schema to refuse.
func knownReasons(withdrawn map[string]any) map[string]any {
	known := make(map[string]any, len(withdrawn))
	for task, reason := range withdrawn {
		if _, ok := reason.(string); ok {
			reason = string(formatv0.TaskWithdrawalReasonWrongKey)
		}
		known[task] = reason
	}
	return known
}

// readableCourses keeps in the courses of root, the members of an index at their places, the
// members of each course entry at their places, and of those only the entries whose format version
// module-kit reads: an entry of another version, whose format version and release are in their
// forms, is dropped, and so is a course or a member courses that the drops leave with none. A
// courses, a course or an entry that is no object, or one empty as written, is left for the schema
// to refuse. A kept entry holds the course of the ID and version it stands under, and names the
// course's format version.
func readableCourses(root map[string]any) error {
	courses, ok := root[coursesField].(map[string]any)
	if !ok || len(courses) == 0 {
		return nil
	}
	for id, versions := range courses {
		versions, ok := versions.(map[string]any)
		if !ok || len(versions) == 0 {
			continue
		}
		for version, entry := range versions {
			entry, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			e := members(entry, courseEntryMembers)
			if format, ok := e[versionField].(string); ok && !module.ReadsFormat(format) {
				if len(schema.Validate("common.schema.json#/$defs/module_format_version", format)) > 0 ||
					len(schema.Validate("module-index.schema.json#/$defs/release", e["release"])) > 0 {
					return fmt.Errorf("moduleindex: the entry of the course %s %s names no format version or release in its form: %w", id, version, ErrNotIndex)
				}
				delete(versions, version)
				continue
			}
			if course, ok := e["course"].(map[string]any); ok &&
				(course["id"] != id || course["version"] != version || course[versionField] != e[versionField]) {
				return fmt.Errorf("moduleindex: the entry of the course %s %s holds the course %v %v of the format %v: %w",
					id, version, course["id"], course["version"], course[versionField], ErrNotIndex)
			}
			versions[version] = e
		}
		if len(versions) == 0 {
			delete(courses, id)
		}
	}
	if len(courses) == 0 {
		delete(root, coursesField)
	}
	return nil
}

// NewestCourse gives the current version of the course id: the newest by Semantic Versioning of the
// versions that the index names whose format version module-kit reads, ReadsFormat of package
// module. A course is not withdrawn. ok is false when the index names no such version, and a version
// not in the form X.Y.Z, which no index that Read or Build gives names, is skipped.
func NewestCourse(index formatv0.ModuleIndex, id formatv0.ModuleID) (version formatv0.ModuleVersion, ok bool) {
	var newest semver.Version
	for v, entry := range index.Courses[id] {
		parsed, err := semver.Parse(string(v))
		if err != nil || !module.ReadsFormat(string(entry.ModuleFormatVersion)) {
			continue
		}
		if !ok || parsed.Compare(newest) > 0 {
			version, newest, ok = v, parsed, true
		}
	}
	return version, ok
}

func members(object map[string]any, places []string) map[string]any {
	kept := map[string]any{}
	for _, name := range places {
		if member, ok := object[name]; ok {
			kept[name] = member
		}
	}
	return kept
}

// Newest gives the version of the module id that a new attempt takes: the newest by Semantic
// Versioning of the versions that the index names, of those not withdrawn, whatever the reason, and
// whose format version module-kit reads, ReadsFormat of package module. ok is
// false when the index names no such version. The same version is the one by which a module counts
// as teaching the anchor skills of its entry. A version not in the form X.Y.Z, which no index that
// Read or Build gives names, is skipped too.
func Newest(index formatv0.ModuleIndex, id formatv0.ModuleID) (version formatv0.ModuleVersion, ok bool) {
	var newest semver.Version
	for v, entry := range index.Modules[id] {
		parsed, err := semver.Parse(string(v))
		if err != nil || entry.Withdrawn != nil || !module.ReadsFormat(string(entry.ModuleFormatVersion)) {
			continue
		}
		if !ok || parsed.Compare(newest) > 0 {
			version, newest, ok = v, parsed, true
		}
	}
	return version, ok
}
