// Package moduleindex builds the module index of a release from the previous index, the release's
// packages, its tag and its withdrawals, refusing by the rules module-index.*; reads an index of
// any version of the format by the places every version keeps; picks the version of a module
// for a new attempt: the newest by semver that is not withdrawn and lies in the format's window;
// and tells which tasks of a module are withdrawn, and why.
// The CLI's index and open call it, and api.
//
// Build takes a Release — the previous index as its file, or First, the packages that package
// modulepackage built or read, the tag and the withdrawals, of versions and of tasks — and gives
// module-index.json, the canonical text of the index from internal/canonical, or a *Refusal that
// names every breach of the rules of the index, a course that speaks a language one of its grades'
// modules lacks among them. Read reads an index by its members at their places alone, gives every
// entry of whatever format version, and takes a version or a task as withdrawn whatever its reason.
// Newest picks the version of a new attempt, skipping an entry whose format version module-kit does
// not read. WithdrawnTasks names the tasks that no version of a module gives any more, and
// HoldsWithdrawn whether a new version holds one, which Build refuses and the CLI's diff too.
// WithLatest marks in the index of a release the withdrawals that the index of the newest release
// knows, for the CLI's open. Versions are ordered by internal/semver. It checks no signature:
// spec's release-verify does, where a file enters NovaTrail.
package moduleindex
