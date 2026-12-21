// Package course reads a course of the module format and checks it as the format says: the file by
// the YAML rules, the format version it names, its schema, the rule of its grades and that of its
// translations. A course joins modules, one for each school grade, into one line of learning; it is
// no part of a module, and the module index holds its value. The CLI's check-course and index call
// it.
package course
