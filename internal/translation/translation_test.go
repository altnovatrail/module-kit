package translation

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/altnovatrail/module-kit/internal/schema"
)

// A skeleton of every mark, by hand: a text, an array of texts, an empty alt, words, a scene and a
// picture with its size, an element of an array with no text, and an object below a member.
func skeleton() any {
	return map[string]any{
		"title":  &schema.TextPlace{Mark: schema.MarkText, Value: "Steps"},
		"lines":  &schema.TextPlace{Mark: schema.MarkText, Value: []any{"one", "two"}},
		"alt":    &schema.TextPlace{Mark: schema.MarkText, Value: ""},
		"units":  &schema.TextPlace{Mark: schema.MarkWords, Value: []any{"rung"}},
		"scene":  &schema.TextPlace{Mark: schema.MarkStrings, Value: map[string]any{"label": "A", "size": int64(2), "parts": []any{"x"}}},
		"items":  []any{schema.NoText{}, map[string]any{"text": &schema.TextPlace{Mark: schema.MarkText, Value: "b"}}},
		"figure": map[string]any{"picture": &schema.TextPlace{Mark: schema.MarkPicture, Value: "a.png"}, "width": &schema.TextPlace{Mark: schema.MarkPicture, Value: int64(3)}},
	}
}

func given() map[string]any {
	return map[string]any{
		"title": "Ступеньки", "lines": []any{"один", "два"}, "alt": "", "units": []any{"ступенька", "ступеньки"},
		"scene": map[string]any{"label": "А", "size": 2.0, "parts": []any{"х"}},
		"items": []any{map[string]any{}, map[string]any{"text": "б"}}, "figure": map[string]any{},
	}
}

// A translation that holds every text at its place, and nothing else, has no problem; each way to
// hold another is one problem at its place.
func TestProblems(t *testing.T) {
	if p := Problems(skeleton(), given()); len(p) > 0 {
		t.Fatalf("Problems = %v", p)
	}
	for _, c := range []struct {
		name    string
		change  func(g map[string]any)
		pointer string
		says    string
	}{
		{"a member of no text", func(g map[string]any) { g["id"] = "x" }, "#/id", "no text of its base"},
		{"a text left out", func(g map[string]any) { delete(g, "title") }, "#/title", "lacks the text"},
		{"an object left out", func(g map[string]any) { delete(g, "figure") }, "#/figure", "lacks the texts"},
		{"a number for a text", func(g map[string]any) { g["title"] = int64(1) }, "#/title", "a text, as its base"},
		{"an alt that is not empty", func(g map[string]any) { g["alt"] = "a" }, "#/alt", "empty where its base is empty"},
		{"a text emptied", func(g map[string]any) { g["title"] = "" }, "#/title", "empty where its base is empty"},
		{"one text of two", func(g map[string]any) { g["lines"] = []any{"один"} }, "#/lines", "2 texts"},
		{"no words", func(g map[string]any) { g["units"] = []any{} }, "#/units", "the words of its language"},
		{"a scene with a part more", func(g map[string]any) { g["scene"].(map[string]any)["parts"] = []any{"х", "у"} }, "#/scene", "the same in all but its strings"},
		{"a scene with another number", func(g map[string]any) { g["scene"].(map[string]any)["size"] = int64(3) }, "#/scene", "the same in all but its strings"},
		{"an array of another length", func(g map[string]any) { g["items"] = []any{map[string]any{}} }, "#/items", "an array of 2 elements"},
		{"a text where none is", func(g map[string]any) { g["items"].([]any)[0] = map[string]any{"text": "a"} }, "#/items/0", "holds {}"},
		{"an array for an object", func(g map[string]any) { g["figure"] = []any{} }, "#/figure", "an object, as its base"},
		{"a picture without its size", func(g map[string]any) { g["figure"] = map[string]any{"picture": "b.png"} }, "#/figure/width", "with it its width"},
	} {
		g := given()
		c.change(g)
		problems := Problems(skeleton(), g)
		if !slices.ContainsFunc(problems, func(p Problem) bool { return p.Pointer == c.pointer && strings.Contains(p.Message, c.says) }) {
			t.Errorf("%s: Problems = %v, want one at %s that says %q", c.name, problems, c.pointer, c.says)
		}
	}
	if p := Problems(map[string]any{"a": &schema.TextPlace{Mark: "other", Value: "x"}}, map[string]any{"a": "y"}); len(p) != 1 ||
		!strings.Contains(p[0].Message, "no such mark") {
		t.Errorf("an unknown mark: %v", p)
	}
	if p := Problems(map[string]any{"a": &schema.TextPlace{Mark: schema.MarkText, Value: int64(1)}}, map[string]any{"a": "y"}); len(p) != 1 ||
		!strings.Contains(p[0].Message, "marks it wrongly") {
		t.Errorf("a text place that holds no text: %v", p)
	}
}

// The part in a language is its base with the texts at their places and a picture of the
// translation's own, and the base and the translation stay as they were.
func TestOf(t *testing.T) {
	base := map[string]any{"id": "a", "title": "Steps", "figure": map[string]any{"picture": "a.png", "width": int64(3), "alt": "A"}}
	s := map[string]any{"title": &schema.TextPlace{Mark: schema.MarkText, Value: "Steps"},
		"figure": map[string]any{"picture": &schema.TextPlace{Mark: schema.MarkPicture, Value: "a.png"},
			"width": &schema.TextPlace{Mark: schema.MarkPicture, Value: int64(3)}, "alt": &schema.TextPlace{Mark: schema.MarkText, Value: "A"}}}
	own := map[string]any{"title": "Ступеньки", "figure": map[string]any{"picture": "b.png", "width": int64(4), "alt": "Б"}}
	if p := Problems(s, own); len(p) > 0 {
		t.Fatal(p)
	}
	got := Of("manifest", base, s, own)
	want := map[string]any{"id": "a", "title": "Ступеньки", "figure": map[string]any{"picture": "b.png", "width": int64(4), "alt": "Б"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Of = %v", got)
	}
	keep := Of("manifest", base, s, map[string]any{"title": "Т", "figure": map[string]any{"alt": "Б"}})
	if figure := keep.(map[string]any)["figure"].(map[string]any); figure["picture"] != "a.png" || figure["alt"] != "Б" {
		t.Errorf("the base's picture does not stand: %v", figure)
	}
	if base["title"] != "Steps" || own["title"] != "Ступеньки" {
		t.Error("Of changed what it was given")
	}
}

// A choice of a workbook's box moves too, and a key that is none of the base's options stays.
func TestMoveChoices(t *testing.T) {
	base := map[string]any{"items": []any{map[string]any{"line": []any{
		map[string]any{"text": "a"},
		map[string]any{"binding": "box", "check": map[string]any{"kind": "choice", "options": []any{"<", ">"}, "key": ">",
			"trap_values": []any{map[string]any{"value": "<"}}}},
		map[string]any{"binding": "box", "check": map[string]any{"kind": "choice", "options": []any{"x", "y"}, "key": "z"}},
		map[string]any{"binding": "box", "check": map[string]any{"kind": "number", "key": "1"}},
	}}}}
	task := map[string]any{"items": []any{map[string]any{"line": []any{
		map[string]any{"text": "а"},
		map[string]any{"binding": "box", "check": map[string]any{"kind": "choice", "options": []any{"меньше", "больше"}, "key": ">",
			"trap_values": []any{map[string]any{"value": "<"}}}},
		map[string]any{"binding": "box", "check": map[string]any{"kind": "choice", "options": []any{"х", "у"}, "key": "z"}},
		map[string]any{"binding": "box", "check": map[string]any{"kind": "number", "key": "1"}},
	}}}}
	moveChoices(base, task)
	line := task["items"].([]any)[0].(map[string]any)["line"].([]any)
	if check := line[1].(map[string]any)["check"].(map[string]any); check["key"] != "больше" ||
		check["trap_values"].([]any)[0].(map[string]any)["value"] != "меньше" {
		t.Errorf("the box's choice is %v", check)
	}
	if check := line[2].(map[string]any)["check"].(map[string]any); check["key"] != "z" {
		t.Errorf("a key of no option moved: %v", check)
	}
}

// A part that holds no text has a translation only when it is empty, and then is itself; one that
// holds a text gives the part in the language, or the problems of the translation.
func TestIn(t *testing.T) {
	vectors := map[string]any{"states": []any{}}
	if _, p := In("scene-vectors", vectors, map[string]any{"a": "b"}); len(p) != 1 {
		t.Errorf("a translation of a part with no text: %v", p)
	}
	if got, p := In("scene-vectors", vectors, map[string]any{}); len(p) > 0 || !reflect.DeepEqual(got, vectors) {
		t.Errorf("an empty translation of a part with no text: %v, %v", got, p)
	}
	graph := map[string]any{"skills": map[string]any{"a": map[string]any{"title": "A", "description": "The a."}}}
	if got, p := In("skill-graph", graph, map[string]any{"skills": map[string]any{"a": map[string]any{"title": "А", "description": "Это а."}}}); len(p) > 0 ||
		got.(map[string]any)["skills"].(map[string]any)["a"].(map[string]any)["title"] != "А" {
		t.Errorf("the skill graph in a language: %v, %v", got, p)
	}
	if _, p := In("skill-graph", graph, map[string]any{}); len(p) == 0 {
		t.Error("a translation with no text of its skill graph has no problem")
	}
}

// SameButStrings tells a number by its value, an integer or a double, and a null from false.
func TestSameButStrings(t *testing.T) {
	for _, c := range []struct {
		a, b any
		want bool
	}{
		{int64(2), 2.0, true}, {2, int64(2), true}, {int64(2), 2.5, false}, {nil, false, false}, {true, true, true},
		{"a", 1.0, false}, {[]any{1.0}, map[string]any{}, false}, {map[string]any{"a": 1.0}, map[string]any{"b": 1.0}, false},
		{map[string]any{"a": "x"}, map[string]any{"a": "y"}, true}, {[]any{"x"}, []any{"y", "z"}, false},
		{map[string]any{"a": "x"}, []any{}, false}, {[]any{"x"}, []any{1.0}, false}, {map[string]any{"a": 1.0}, map[string]any{"a": 2.0}, false},
	} {
		if got := SameButStrings(c.a, c.b); got != c.want {
			t.Errorf("SameButStrings(%v, %v) = %t", c.a, c.b, got)
		}
	}
}
