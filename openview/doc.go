// Package openview builds the open view of a part of a module and of an instance of a template —
// what the learner's app receives: the part without its closed fields — from the marks x-open in
// the schemas of the format, and the digest of the open view of a task and of an instance.
// api, tutor's eval runner and the CLI's open call it.
//
// Manifest, SkillGraph, Traps, Techniques, SolvingSteps, ReadingList, Lesson and Task take a part
// as the type of formatv0 holds it and give its open view as the type of formatv0/open holds it.
// The walk of the schemas is internal/schema's: a mark counts only where its subschema applies and
// passes, and no list of fields is kept here. The open view of an instance of a template
// is the open view of a task: Task of what template.Instance gives. TaskDigest gives the
// digest of the open view of a task or of an instance: sha256: of its canonical text, by
// internal/canonical. TaskView and ManifestView give the open view as the JSON value before
// any type holds it, TaskView with the digest of its canonical text, for the CLI's open, which
// writes the value whose text the digest is of.
//
// A module's texts in a language: TextLanguage finds the text language of a screen among the
// module's languages, InLanguage gives the canonical view in it, every part with its translation
// laid over it, so that the functions above give its open views and template.Instance its
// instances in that language, and BaseOption gives the base's option at the place of an option
// tapped in a language, which is what api keeps.
package openview
