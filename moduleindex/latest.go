package moduleindex

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/altnovatrail/spec/types/formatv0"
)

// ErrLatest is an index given as the newest that is not an index of a release at or after the one
// it is given with: it lacks an entry of that release's index, holds one otherwise than it was, or
// does not keep its withdrawal.
var ErrLatest = errors.New("not an index of a release at or after the release's")

// WithLatest gives the index of a release with the withdrawals that the index of the newest release
// marks: each entry of release as it is, but withdrawn whenever latest withdraws it, by latest's
// reason, and with the tasks that latest withdraws of it, by their reasons; and each entry of a
// course of release as it is, since a course is not withdrawn. Only the newest index knows of every
// withdrawal so far, and a version that it withdraws is no version to show, whatever the release
// that published it says. Newest of the index it gives is then the version that the page of samples
// of canvas takes of a module, as the CLI's open does. A task that latest withdraws at a version
// that release lacks is given by no version of release either, so which tasks to leave out is
// WithdrawnTasks of latest.
//
// Every later index keeps every entry of a module or a course that it still names as it was, and a
// withdrawal with its reason (module-index.entries-kept, module-index.known-withdrawals); a module or
// a course that latest no longer names has left modules, and is left out with every version, as
// there is nothing of it to show. An index has no release of its own, so an index built before a
// module came is told from one after it left only by the versions of the modules both name: the
// caller gives as latest the index of the newest release it fetched. So an entry of release that
// latest lacks while it names its module or course, holds otherwise or does not keep withdrawn gives
// ErrLatest, and so does a latest that names no module and no course, which no release builds; an
// entry of latest that release lacks, of a later release, is left out. latest may be release itself.
// Neither index is changed.
func WithLatest(release, latest formatv0.ModuleIndex) (formatv0.ModuleIndex, error) {
	if len(latest.Modules) == 0 && len(latest.Courses) == 0 {
		return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the newest index names no module and no course: %w", ErrLatest)
	}
	merged := formatv0.ModuleIndex{
		ModuleFormatVersion: release.ModuleFormatVersion,
		Modules:             make(map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.Entry, len(release.Modules)),
	}
	for _, id := range slices.Sorted(maps.Keys(release.Modules)) {
		if _, named := latest.Modules[id]; !named {
			continue
		}
		versions := release.Modules[id]
		merged.Modules[id] = make(map[formatv0.ModuleVersion]formatv0.Entry, len(versions))
		for _, version := range slices.Sorted(maps.Keys(versions)) {
			entry := versions[version]
			later, ok := latest.Modules[id][version]
			if !ok {
				return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the newest index has no %s %s: %w", id, version, ErrLatest)
			}
			if !kept(entry, later) {
				return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the newest index holds %s %s otherwise than the release's: %w", id, version, ErrLatest)
			}
			entry.Withdrawn, entry.WithdrawnTasks = later.Withdrawn, maps.Clone(later.WithdrawnTasks)
			merged.Modules[id][version] = entry
		}
	}
	for _, id := range slices.Sorted(maps.Keys(release.Courses)) {
		if _, named := latest.Courses[id]; !named {
			continue
		}
		for _, version := range slices.Sorted(maps.Keys(release.Courses[id])) {
			entry := release.Courses[id][version]
			if later, ok := latest.Courses[id][version]; !ok || !reflect.DeepEqual(entry, later) {
				return formatv0.ModuleIndex{}, fmt.Errorf("moduleindex: the newest index has no course %s %s as the release's: %w", id, version, ErrLatest)
			}
			if merged.Courses == nil {
				merged.Courses = map[formatv0.ModuleID]map[formatv0.ModuleVersion]formatv0.CourseEntry{}
			}
			if merged.Courses[id] == nil {
				merged.Courses[id] = map[formatv0.ModuleVersion]formatv0.CourseEntry{}
			}
			merged.Courses[id][version] = entry
		}
	}
	return merged, nil
}

// kept says whether a later index holds an entry as it was: every member the same, but that a
// version not yet withdrawn may since have been, and so may tasks of it.
func kept(entry, later formatv0.Entry) bool {
	if entry.Withdrawn != nil && (later.Withdrawn == nil || *later.Withdrawn != *entry.Withdrawn) {
		return false
	}
	for task, reason := range entry.WithdrawnTasks {
		if since, ok := later.WithdrawnTasks[task]; !ok || since != reason {
			return false
		}
	}
	entry.Withdrawn, later.Withdrawn = nil, nil
	entry.WithdrawnTasks, later.WithdrawnTasks = nil, nil
	return reflect.DeepEqual(entry, later)
}
