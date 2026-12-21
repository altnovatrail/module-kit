// Package translation reads the translations of a module: a file of translations/<language>/ holds,
// at the places of its base file, the texts that the schemas mark x-text, and nothing else. What a
// translation gives at a place its mark says: "text", a string, or an array of as many strings;
// "words", an array of its own; "strings", JSON by a widget kind's schema, the same as the base's
// but in its strings; "picture", a picture of its own with its size, or nothing. The part in the
// language of a translation is its base with the translation's texts at their places, and, of a
// task, each choice keyed by the option of the language at the place of the base's key.
//
// The module check, the open view in a language and the vector test call it.
package translation
