package schema

import (
	"slices"
	"strings"
)

// The marks x-text, by what a translation gives at the place a subschema marks: a text, or an
// array of as many texts; the words of its language, an array of its own; a widget kind's scene,
// given whole, the same as the base's in all but its strings; and a picture of its own with its
// size, or nothing, so that the base's stands.
const (
	MarkText    = "text"
	MarkWords   = "words"
	MarkStrings = "strings"
	MarkPicture = "picture"
)

// A TextPlace is a place of a part that holds a text of its explanation language: the mark x-text
// of a subschema that applies there, and the base's value at it.
type TextPlace struct {
	Mark  string
	Value any
}

// NoText stands in a skeleton for an element of an array that holds no text, where a translation
// holds an empty object.
type NoText struct{}

// Texts gives the skeleton of value, valid against the schema at location, as Validate takes it:
// the places of value that a translation gives, as the format's mark x-text says. It is
// map[string]any or []any as value is, with a *TextPlace at each text place, NoText for an element
// of an array that holds none, and, below an object, only the members that hold a text; nil when
// value holds no text. The mark of a member counts where a subschema of its place that applies and
// passes carries it, as Open reads x-open, so a branch of a part marks the texts of that branch
// alone; below a text place nothing is read. It panics as Open does.
func Texts(location string, value any) any {
	s := format()
	file, fragment, _ := strings.Cut(location, "#")
	return s.texts(value, s.applicable(value, s.subschemaAt(file, fragment)))
}

func (s *set) texts(value any, applied []subschema) any {
	switch v := value.(type) {
	case []any:
		elements := make([]any, len(v))
		held := false
		for i, element := range v {
			elements[i] = s.texts(element, s.elementSchemas(applied, element, i))
			if elements[i] == nil {
				elements[i] = NoText{}
			} else {
				held = true
			}
		}
		if !held {
			return nil
		}
		return elements
	case map[string]any:
		fields := map[string]any{}
		for key, field := range v {
			subs := s.fieldSchemas(applied, key)
			if i := slices.IndexFunc(subs, func(n subschema) bool { _, ok := n.object()["x-text"].(string); return ok }); i >= 0 {
				fields[key] = &TextPlace{Mark: subs[i].object()["x-text"].(string), Value: v[key]}
				continue
			}
			if inner := s.texts(field, s.applicable(field, subs...)); inner != nil {
				fields[key] = inner
			}
		}
		if len(fields) == 0 {
			return nil
		}
		return fields
	}
	return nil
}

// TextsOf is a skeleton's texts as a translation holds them, each the base's own: what a translator
// starts from, and the translation of a module that changes nothing, by which the tests try the
// walk of the marks on every example. A picture place is left out, so that the base's picture stands.
func TextsOf(skeleton any) any {
	switch v := skeleton.(type) {
	case NoText:
		return map[string]any{}
	case []any:
		elements := make([]any, len(v))
		for i, element := range v {
			elements[i] = TextsOf(element)
		}
		return elements
	case *TextPlace:
		return copied(v.Value)
	case map[string]any:
		fields := map[string]any{}
		for key, inner := range v {
			if place, ok := inner.(*TextPlace); ok && place.Mark == MarkPicture {
				continue
			}
			fields[key] = TextsOf(inner)
		}
		return fields
	}
	return nil
}

// Copied gives a JSON value as new maps and slices, so that what is built of it leaves it as it is.
func Copied(value any) any {
	return copied(value)
}
