package verdict

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/altnovatrail/spec/types/formatv0"
)

func stateSlot(predicate string) AnswerSlot {
	return AnswerSlot{Binding: string(formatv0.AnswerSlotBindingWidget), Check: formatv0.Check{Kind: formatv0.CheckKindState, Predicate: &predicate}}
}

// A state and a scene are read into Starlark as the format reads them, and the predicate's result
// gives the verdict: True correct, False not_yet; no state blank; a state with a number that is no
// whole number, an error and a result that is not a bool unchecked.
func TestOfState(t *testing.T) {
	scene := json.RawMessage(`{"goal": {"folds": 1, "painted": ["a1", "b2"]}}`)
	for _, c := range []struct {
		name, predicate, state string
		want                   SlotVerdict
	}{
		{"a state that meets the goal", `sorted(state["painted"]) == sorted(scene["goal"]["painted"])`, `{"painted": ["b2", "a1"]}`, SlotVerdict{Verdict: Correct}},
		{"a state that misses it", `state["painted"] == scene["goal"]["painted"]`, `{"painted": ["a1"]}`, SlotVerdict{Verdict: NotYet}},
		{"a whole number written with a point is an int", `state["folds"] == scene["goal"]["folds"] and type(state["folds"]) == "int"`, `{"folds": 1.0}`, SlotVerdict{Verdict: Correct}},
		{"keys in the order of their UTF-16 code units", `list(state.keys()) == ["\U0001F600", "｡"]`, `{"｡": 1, "😀": 2}`, SlotVerdict{Verdict: Correct}},
		{"null is None in a list", `state[0] == None and state[1] == True`, `[null, true]`, SlotVerdict{Verdict: Correct}},
		{"no state", `True`, ``, SlotVerdict{Verdict: Unreadable, Reason: Blank}},
		{"a state of null", `True`, `null`, SlotVerdict{Verdict: Unreadable, Reason: Blank}},
		{"a number that is no whole number", `True`, `{"folds": [1, 0.5]}`, SlotVerdict{Verdict: Unchecked}},
		{"a number that is no whole number in an object", `True`, `{"a": {"b": 2.5}}`, SlotVerdict{Verdict: Unchecked}},
		{"a key the state lacks", `state["missing"] == 1`, `{}`, SlotVerdict{Verdict: Unchecked}},
		{"a result that is no bool", `1`, `{}`, SlotVerdict{Verdict: Unchecked}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := OfState(context.Background(), stateSlot(c.predicate), scene, json.RawMessage(c.state))
			if err != nil || got != c.want {
				t.Errorf("OfState gives %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

// What gives no verdict: a done context, a check of another kind or with no predicate, a scene or a
// state that is no JSON value, and a scene that holds a number that is no whole number.
func TestOfStateErrors(t *testing.T) {
	done, cancel := context.WithCancel(context.Background())
	cancel()
	scene := json.RawMessage(`{}`)
	for _, c := range []struct {
		name         string
		ctx          context.Context
		slot         AnswerSlot
		scene, state string
		is           error
	}{
		{"a done context", done, stateSlot("True"), `{}`, `{}`, context.Canceled},
		{"a check of a number", context.Background(), number("1"), `{}`, `{}`, ErrNotState},
		{"no predicate", context.Background(), AnswerSlot{Check: formatv0.Check{Kind: formatv0.CheckKindState}}, `{}`, `{}`, nil},
		{"a scene that is no JSON", context.Background(), stateSlot("True"), `{`, `{}`, nil},
		{"a scene of two values", context.Background(), stateSlot("True"), `{} {}`, `{}`, nil},
		{"a scene with a half", context.Background(), stateSlot("True"), `{"a": 0.5}`, `{}`, nil},
		{"a state that is no JSON", context.Background(), stateSlot("True"), `{}`, `[1,`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.scene != "" {
				scene = json.RawMessage(c.scene)
			}
			got, err := OfState(c.ctx, c.slot, scene, json.RawMessage(c.state))
			if err == nil || (c.is != nil && !errors.Is(err, c.is)) {
				t.Errorf("OfState gives %v, %v; want an error of %v", got, err, c.is)
			}
		})
	}
}

// OfWidget gives the verdict of an item whose one answer slot is checked by state, and an error of
// ErrNotState for any other item; HoldsState says whether the predicate gives True.
func TestOfWidgetAndHoldsState(t *testing.T) {
	predicate := `state == scene`
	item := formatv0.Item{AnswerSlots: []formatv0.AnswerSlot{{Binding: formatv0.AnswerSlotBindingWidget,
		Check: formatv0.Check{Kind: formatv0.CheckKindState, Predicate: &predicate}}}}
	got, err := OfWidget(context.Background(), item, json.RawMessage(`[1]`), json.RawMessage(`[1]`))
	if err != nil || got.Verdict != Correct || len(got.Slots) != 1 {
		t.Errorf("OfWidget gives %v, %v", got, err)
	}
	key := "A"
	choice := formatv0.Item{AnswerSlots: []formatv0.AnswerSlot{{Binding: formatv0.AnswerSlotBindingChoice, Options: []formatv0.Text{"A"},
		Check: formatv0.Check{Kind: formatv0.CheckKindChoice, Key: &key}}}}
	if _, err := OfWidget(context.Background(), choice, json.RawMessage(`{}`), json.RawMessage(`{}`)); !errors.Is(err, ErrNotState) {
		t.Errorf("OfWidget on a choice gives %v", err)
	}
	if _, err := OfWidget(context.Background(), item, json.RawMessage(`{`), json.RawMessage(`[1]`)); err == nil {
		t.Error("OfWidget on a scene that is no JSON gives no error")
	}
	check := item.AnswerSlots[0].Check
	if holds, v, err := HoldsState(context.Background(), check, json.RawMessage(`[1]`), json.RawMessage(`[2]`)); holds || v.Verdict != NotYet || err != nil {
		t.Errorf("HoldsState on a state that misses gives %v, %v, %v", holds, v, err)
	}
	if holds, _, err := HoldsState(context.Background(), check, json.RawMessage(`[1]`), json.RawMessage(`[1]`)); !holds || err != nil {
		t.Errorf("HoldsState on a state that meets gives %v, %v", holds, err)
	}
}

// A predicate of state names scene and state, and nothing else of its own.
func TestCheckStatePredicate(t *testing.T) {
	if err := CheckStatePredicate(`state["a"] == scene["a"]`); err != nil {
		t.Errorf("a predicate on scene and state: %v", err)
	}
	if err := CheckStatePredicate(`answer == 1`); err == nil {
		t.Error("a predicate that names answer gives no error")
	}
}

// OfSlot reads no state: a check of state gives ErrNotState there.
func TestOfSlotOnState(t *testing.T) {
	if _, err := OfSlot(context.Background(), stateSlot("True"), nil); !errors.Is(err, ErrNotState) {
		t.Errorf("OfSlot on a check of state gives %v", err)
	}
}
