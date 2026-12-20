package translation

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/altnovatrail/module-kit/internal/schema"
)

// Folder is the folder of a module that holds its translations, a folder for each language.
const Folder = "translations/"

// The part of a task, whose choices move to the options of a language.
const partTask = "task"

// A Problem is what is wrong at a place of a translation: its place, as a JSON Pointer in URI
// fragment form, and what is wrong there.
type Problem struct {
	Pointer string
	Message string
}

// Problems gives what is wrong with given, the value of a file of a translation, against the
// skeleton of its base, as schema.Texts gives it: a translation holds the texts of its base at their
// places, and nothing else. None when the translation holds them all, and only them, so that Of may
// lay it over its base.
func Problems(skeleton, given any) []Problem {
	var problems []Problem
	compare(skeleton, given, nil, &problems)
	return problems
}

func compare(skeleton, given any, at []string, problems *[]Problem) {
	problem := func(tokens []string, message string) {
		*problems = append(*problems, Problem{Pointer: schema.Pointer(tokens), Message: message})
	}
	switch s := skeleton.(type) {
	case schema.NoText:
		if object, ok := given.(map[string]any); !ok || len(object) > 0 {
			problem(at, "its base holds no text here, so the translation holds {}")
		}
		return
	case []any:
		elements, ok := given.([]any)
		if !ok || len(elements) != len(s) {
			problem(at, fmt.Sprintf("an array of %s, as its base has, each the translation of the base's at its place", counted(len(s), "element")))
			return
		}
		for i, element := range s {
			compare(element, elements[i], append(slices.Clone(at), strconv.Itoa(i)), problems)
		}
		return
	}
	s, _ := skeleton.(map[string]any)
	object, ok := given.(map[string]any)
	if !ok {
		problem(at, "an object, as its base has here")
		return
	}
	ownPicture := false
	for key, inner := range s {
		if place, ok := inner.(*schema.TextPlace); ok && place.Mark == schema.MarkPicture && hasKey(object, key) {
			ownPicture = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		if !hasKey(s, key) {
			problem(append(slices.Clone(at), key), "holds what is no text of its base: a translation holds the base's texts alone")
		}
	}
	for _, key := range slices.Sorted(maps.Keys(s)) {
		tokens := append(slices.Clone(at), key)
		place, isPlace := s[key].(*schema.TextPlace)
		switch {
		case !isPlace && !hasKey(object, key):
			problem(tokens, "lacks the texts its base holds here")
		case !isPlace:
			compare(s[key], object[key], tokens, problems)
		case place.Mark == schema.MarkPicture:
			if ownPicture && !hasKey(object, key) {
				problem(tokens, fmt.Sprintf("gives a picture of its own, and with it its %s, as its base has", key))
			}
		case !hasKey(object, key):
			problem(tokens, "lacks the text of its base here")
		default:
			if message := placeProblem(place, object[key]); message != "" {
				problem(tokens, message)
			}
		}
	}
}

// placeProblem says what is wrong with a value that a translation gives at a text place, or nothing.
func placeProblem(place *schema.TextPlace, given any) string {
	switch place.Mark {
	case schema.MarkText:
		switch base := place.Value.(type) {
		case string:
			text, ok := given.(string)
			switch {
			case !ok:
				return "a text, as its base has here"
			case (base == "") != (text == ""):
				return "empty where its base is empty, and only there: an empty alt says the picture only decorates"
			}
			return ""
		case []any:
			texts, ok := given.([]any)
			if !ok || len(texts) != len(base) || slices.ContainsFunc(texts, notString) {
				return fmt.Sprintf("%s, as its base has here, each the translation of the base's at its place", counted(len(base), "text"))
			}
			return ""
		}
		return "a text place of the base that holds no text: the schema marks it wrongly"
	case schema.MarkWords:
		if words, ok := given.([]any); !ok || len(words) == 0 || slices.ContainsFunc(words, notString) {
			return "the words of its language, an array of its own"
		}
		return ""
	case schema.MarkStrings:
		if !SameButStrings(place.Value, given) {
			return "the base's value, the same in all but its strings: a translation changes the words a widget draws, never its parts, numbers or keys"
		}
		return ""
	}
	return fmt.Sprintf("x-text %q: module-kit knows no such mark", place.Mark)
}

// SameButStrings says whether given is value with nothing changed but strings: the same members,
// lengths, numbers, booleans and nulls at the same places.
func SameButStrings(value, given any) bool {
	switch v := value.(type) {
	case string:
		_, ok := given.(string)
		return ok
	case []any:
		g, ok := given.([]any)
		if !ok || len(g) != len(v) {
			return false
		}
		for i := range v {
			if !SameButStrings(v[i], g[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		g, ok := given.(map[string]any)
		if !ok || len(g) != len(v) {
			return false
		}
		for key, member := range v {
			if other, ok := g[key]; !ok || !SameButStrings(member, other) {
				return false
			}
		}
		return true
	}
	return sameScalar(value, given)
}

// sameScalar says whether two JSON values that are no string, array or object are the same: a
// number by its value, whether the reader gave it as an integer or a double.
func sameScalar(a, b any) bool {
	if x, ok := number(a); ok {
		y, ok := number(b)
		return ok && x == y
	}
	return a == b
}

func number(value any) (float64, bool) {
	switch v := value.(type) {
	case int64:
		return float64(v), true
	case int:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

// Of gives the part in the language of a translation: base, a value of part valid against its
// schema, with the translation's texts at their places, and, of a task, the key, the trap values and
// the option keys of each choice moved to the options of the translation at the places of the base's
// options that they name. skeleton is the base's, and given passed Problems against it. The part is
// made of new maps and slices, and base and given are left as they are.
func Of(part string, base, skeleton, given any) any {
	value := overlay(base, skeleton, given)
	if part == partTask {
		moveChoices(base, value)
	}
	return value
}

func overlay(base, skeleton, given any) any {
	switch s := skeleton.(type) {
	case []any:
		elements, _ := base.([]any)
		translated, _ := given.([]any)
		out := make([]any, len(elements))
		for i := range elements {
			out[i] = overlay(elements[i], s[i], translated[i])
		}
		return out
	case map[string]any:
		object, _ := base.(map[string]any)
		translated, _ := given.(map[string]any)
		out, _ := schema.Copied(object).(map[string]any)
		for key, inner := range s {
			if _, isPlace := inner.(*schema.TextPlace); !isPlace {
				out[key] = overlay(object[key], inner, translated[key])
			} else if value, ok := translated[key]; ok {
				out[key] = schema.Copied(value)
			}
		}
		return out
	}
	return schema.Copied(base)
}

// moveChoices keys each choice of task, a task in the language of a translation, by the option of
// that language at the place of the base's option that the key, a trap value and an option key name:
// a choice is judged by the place of its key among its options in every language.
func moveChoices(base, task any) {
	baseItems := members(base, "items")
	for i, item := range members(task, "items") {
		baseSlots := answerSlots(baseItems[i])
		for k, slot := range answerSlots(item) {
			check, _ := field(slot, "check").(map[string]any)
			if check["kind"] != "choice" {
				continue
			}
			was, is := choiceOptions(baseSlots[k]), choiceOptions(slot)
			moved := func(option any) any {
				if at := slices.Index(was, option); at >= 0 && at < len(is) {
					return is[at]
				}
				return option
			}
			if key, ok := check["key"]; ok {
				check["key"] = moved(key)
			}
			for _, trap := range members(check, "trap_values") {
				if value, ok := trap.(map[string]any); ok {
					value["value"] = moved(value["value"])
				}
			}
			for _, entry := range members(check, "option_keys") {
				if value, ok := entry.(map[string]any); ok {
					value["option"] = moved(value["option"])
				}
			}
		}
	}
}

// answerSlots gives the answer slots of an item, as JSON: those of a handwriting sheet, or each box
// of a workbook's line, a part of it with a binding.
func answerSlots(item any) []any {
	if slots, ok := field(item, "answer_slots").([]any); ok {
		return slots
	}
	var boxes []any
	for _, part := range members(item, "line") {
		if hasKey(part, "binding") {
			boxes = append(boxes, part)
		}
	}
	return boxes
}

// choiceOptions gives the options of a choice: of an answer slot bound choice, its own; of a choice
// written by hand, its check's.
func choiceOptions(slot any) []any {
	if field(slot, "binding") == "choice" {
		options, _ := field(slot, "options").([]any)
		return options
	}
	options, _ := field(field(slot, "check"), "options").([]any)
	return options
}

func field(value any, key string) any {
	object, _ := value.(map[string]any)
	return object[key]
}

func members(value any, key string) []any {
	elements, _ := field(value, key).([]any)
	return elements
}

func hasKey(value any, key string) bool {
	object, _ := value.(map[string]any)
	_, ok := object[key]
	return ok
}

func notString(value any) bool {
	_, ok := value.(string)
	return !ok
}

func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// In gives the part in the language of a translation: base, a value valid against the schema of
// part, a term of the layout such as task, and given, the value of the file of the translation that
// translates it. It gives the problems of given instead, when it holds other than the texts of base
// at their places, and the part itself, when base holds no text and given is empty.
func In(part string, base, given any) (any, []Problem) {
	skeleton := schema.Texts(part+".schema.json", base)
	if skeleton == nil {
		if object, ok := given.(map[string]any); ok && len(object) == 0 {
			return schema.Copied(base), nil
		}
		return nil, []Problem{{Pointer: "#", Message: "its base holds no text, so it has no translation"}}
	}
	if problems := Problems(skeleton, given); len(problems) > 0 {
		return nil, problems
	}
	return Of(part, base, skeleton, given), nil
}
