// Package moduleversion compares a new version of a module with its published ones: it finds the
// part of the version that the change asks for, by the format's table of changes and parts, and
// reports every change at its place. The CLI's diff calls it, and
// module-registry from stage 4.
//
// Compare reads each published package by the chain of digests, without the files of its device
// part, and compares the new version with the newest published one: Changes gives the part and the
// changes of two packages of one module and one version of the format, each row of the table at its
// place, a translation into a new language among them, and anything else that differs as a patch.
// Steps, StepPart and SameMajor give the rule of 0.y.z: the next versions after a version, the part
// a step raises, and whether two versions are of the same major, as diff and api read it. Compare
// holds the rules module-version.*, Rules, each a Breach of the Comparison: above against every
// published version, step against the newest, and the others by the places that every version
// keeps, so that they hold through a move of the format too; a published package of an earlier
// version of the format is read by those places alone, and the part of a move is major while the
// format is v0.
package moduleversion
