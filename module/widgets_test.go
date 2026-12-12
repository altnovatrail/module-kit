package module

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/canonical"
	"github.com/altnovatrail/module-kit/verdict"
)

// task.option-keys on a choice with option keys: each option once, as written, and nothing else; no
// two keys for the same JSON value, 2.0 being the integer 2; no number in a key that is no integer.
func TestOptionKeys(t *testing.T) {
	choice := func(keys ...string) verdict.AnswerSlot {
		key := "A"
		check := formatv0.Check{Kind: formatv0.CheckKindChoice, Key: &key}
		for _, k := range keys {
			option, value, _ := strings.Cut(k, "=")
			check.OptionKeys = append(check.OptionKeys, formatv0.OptionKey{Option: formatv0.Text(option), Key: json.RawMessage(value)})
		}
		return verdict.AnswerSlot{Binding: string(formatv0.AnswerSlotBindingChoice), Options: []formatv0.Text{"A", "B"}, Check: check}
	}
	for _, c := range []struct {
		name string
		slot verdict.AnswerSlot
		want string
	}{
		{"no option keys", choice(), ""},
		{"a key for each option", choice(`A={"cards": [1, 2.0]}`, `B={"cards": [1, 3]}`), ""},
		{"an option that is none of the choice's", choice(`A=1`, `C=2`), "#/check/option_keys/1/option the option C is none"},
		{"an option twice", choice(`A=1`, `A=2`), "#/check/option_keys/1/option the option A has a key twice"},
		{"a half in a key", choice(`A=[0.5]`, `B=2`), "#/check/option_keys/0/key the key holds a number that is no integer"},
		{"two keys for the same value", choice(`A={"n": 2}`, `B={"n": 2.0}`), `#/check/option_keys/1/key the key {"n":2} stands for an option before it too`},
		{"an option with no key", choice(`A=1`), "#/check/option_keys the option B has no key"},
	} {
		t.Run(c.name, func(t *testing.T) {
			found := optionKeys(c.slot)
			got := ""
			if len(found) > 0 {
				got = at(found[0].tokens...) + " " + found[0].message
			}
			if len(found) > 1 || !strings.HasPrefix(got, c.want) || (c.want == "") != (got == "") {
				t.Errorf("optionKeys gives %q; want %q", got, c.want)
			}
		})
	}
}

// module.widget-numbers finds the first number that the canonical text cannot write, in the order
// of the places: no integer, or an integer beyond ±(2^53 − 1).
func TestFirstUnwritable(t *testing.T) {
	for _, c := range []struct {
		name  string
		value any
		want  string
	}{
		{"whole numbers", map[string]any{"a": []any{int64(1), 2.0, "x", nil}}, ""},
		{"a half in a list", []any{int64(1), 0.5}, "#/s/1"},
		{"the first member by its name", map[string]any{"b": 0.5, "a": map[string]any{"c": 1.5}}, "#/s/a/c"},
		{"an integer beyond the bound", map[string]any{"n": int64(canonical.MaxInteger + 1)}, "#/s/n"},
		{"a double beyond the bound", []any{1e300}, "#/s/0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			place, _, ok := firstUnwritable(c.value, []string{"s"})
			if place != c.want || ok != (c.want != "") {
				t.Errorf("firstUnwritable gives %q, %v; want %q", place, ok, c.want)
			}
		})
	}
}

// task.state-predicate wants False, not_yet, on a state that does not meet the goal: a state the
// predicate errs on is unchecked, and breaks the rule; and a bundle's file that its schema refuses
// leaves the other kinds checked.
func TestStatePredicateAndKinds(t *testing.T) {
	for _, c := range []struct {
		name string
		more fstest.MapFS
		want []string
	}{
		{"a state the predicate errs on", fstest.MapFS{"scene-vectors/paint-two-cells.yaml": file(
			"id: paint-two-cells\nstates:\n  - state: {painted: [a1, b2], folds: 0}\n    meets: true\n  - state: {folds: 0}\n    meets: false\n")},
			[]string{"tasks/paint-two-cells.yaml #/items/0/answer_slots/0/check/predicate task.state-predicate"}},
		{"two kinds broken", fstest.MapFS{"widgets/cards.bundle.json": file(`{"kind": "cards"}`), "widgets/cells.handles.json": nil},
			[]string{"tasks/paint-two-cells.yaml module.widgets", "widgets/cards.bundle.json module.widgets"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			report, err := Check(context.Background(), with(example("with-a-widget"), c.more))
			if err != nil {
				t.Fatal(err)
			}
			if got := shortReport(report); !slices.Equal(got, c.want) {
				t.Errorf("the breaches are %q; want %q\n%s", got, c.want, report)
			}
		})
	}
}

// module.widgets on a step that hides a part: its kind's bundle speaks the widget protocol 1.3 or a
// later minor version of 1, and the breach is the lesson's.
func TestHiddenNeedsProtocol13(t *testing.T) {
	example := example("with-lessons")
	lesson := strings.Replace(string(example["lessons/posts-on-a-fence.yaml"].Data),
		"view: {scene: fence, moves: []}", "view: {scene: fence, moves: [], hidden: [M]}", 1)
	bundleFile := string(example["widgets/cards.bundle.json"].Data)
	for _, c := range []struct {
		name     string
		hides    bool
		protocol string
		want     []string
	}{
		{"no step hides a part, on 1.2", false, "1.2", nil},
		{"a step hides a part, on 1.2", true, "1.2", []string{"lessons/posts-on-a-fence.yaml module.widgets"}},
		{"a step hides a part, on 1.3", true, "1.3", nil},
		{"a step hides a part, on 1.10", true, "1.10", nil},
		{"a step hides a part, on 2.3", true, "2.3", []string{"lessons/posts-on-a-fence.yaml module.widgets"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			more := fstest.MapFS{"widgets/cards.bundle.json": file(strings.Replace(bundleFile, `"protocol": "1.2"`, `"protocol": "`+c.protocol+`"`, 1))}
			if c.hides {
				more["lessons/posts-on-a-fence.yaml"] = file(lesson)
			}
			report, err := Check(context.Background(), with(example, more))
			if err != nil {
				t.Fatal(err)
			}
			if got := shortReport(report); !slices.Equal(got, c.want) {
				t.Errorf("the breaches are %q; want %q\n%s", got, c.want, report)
			}
			if len(c.want) > 0 && !strings.Contains(report.Breaches[0].Message, "speaks the widget protocol "+c.protocol+", which has no hidden") {
				t.Errorf("the breach says %q", report.Breaches[0].Message)
			}
		})
	}
}
