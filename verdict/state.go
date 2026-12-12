package verdict

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"slices"
	"unicode/utf16"

	"github.com/altnovatrail/spec/types/formatv0"
	"go.starlark.net/starlark"

	"github.com/altnovatrail/module-kit/internal/sandbox"
)

// The names that a predicate of a state is written on: the scene of the task's widget and the state
// that the widget reports.
const (
	sceneName = "scene"
	stateName = "state"
)

// ErrNotState is what a check of state gives on a value read as text, and the other kinds on a
// state: a state is the JSON value a widget reports, and only a check of state reads one.
var ErrNotState = errors.New("only a check of state reads a widget's state, and it reads nothing else")

// OfState gives the verdict of an answer slot checked by state on the state that the task's widget
// reports, a JSON value, with the scene of the task's widget, the value of its field scene: nil or
// the JSON null when the device reported no state, which is unreadable, blank. The state and the
// scene are read into Starlark as the format reads them — an object is a dict, its keys in the order
// of their UTF-16 code units, a whole number an int, whether it is written 2 or 2.0, null None —,
// and the predicate on them runs in the sandbox, with the limits of a predicate and ctx: True is
// correct and False not_yet; a state with a number that is no whole number, an error, as a key the
// state lacks, a result that is not a bool, the limit of steps, module-kit's clock and a panic of
// the interpreter are unchecked.
//
// An error gives no verdict: ctx is done before the verdict, or stops the predicate as it runs; the
// slot is not checked by state, or its check has no predicate; the state or the scene is no JSON
// value; or the scene holds a number that is no whole number, which the format refuses in a module.
func OfState(ctx context.Context, slot AnswerSlot, scene, state json.RawMessage) (SlotVerdict, error) {
	if err := ctx.Err(); err != nil {
		return SlotVerdict{}, fmt.Errorf("verdict: %w", err)
	}
	v, err := stateVerdict(ctx, slot.Check, scene, state)
	if err != nil {
		return SlotVerdict{}, fmt.Errorf("verdict: %w", err)
	}
	return v, nil
}

// OfWidget gives the verdict of an item of a task on a widget whose one answer slot is bound widget
// and checked by state, on the state the widget reports and the task's scene, as OfState gives it
// for the answer slot. An error gives no verdict: the item has another answer slot than one checked
// by state, or OfState gives one.
func OfWidget(ctx context.Context, item formatv0.Item, scene, state json.RawMessage) (ItemVerdict, error) {
	slots := AnswerSlots(item)
	if len(slots) != 1 || slots[0].Check.Kind != formatv0.CheckKindState {
		return ItemVerdict{}, fmt.Errorf("verdict: %w: the item has answer slots other than one checked by state", ErrNotState)
	}
	v, err := OfState(ctx, slots[0], scene, state)
	if err != nil {
		return ItemVerdict{}, err
	}
	return ItemVerdict{Verdict: ItemOf([]SlotVerdict{v}), Slots: []SlotVerdict{v}}, nil
}

// CheckStatePredicate says whether the expression of a predicate of state is one of the dialect of
// all the Starlark of the format, which names nothing but scene and state, the names that it binds
// itself and the built-in names of the dialect: the rule task.predicate-expression on a check of
// state. The error says why not, at the line and the column where go.starlark.net finds it.
func CheckStatePredicate(expression string) error {
	return sandbox.CheckExpr(expression, sceneName, stateName)
}

// HoldsState says whether the predicate of a check of state holds on a scene and a state, as the
// rule task.state-predicate runs it on each of a task's scene vectors: true when it gives True, and
// false with the verdict it gives otherwise, not_yet on False. An error is OfState's.
func HoldsState(ctx context.Context, check formatv0.Check, scene, state json.RawMessage) (bool, SlotVerdict, error) {
	v, err := OfState(ctx, AnswerSlot{Binding: string(formatv0.AnswerSlotBindingWidget), Check: check}, scene, state)
	return err == nil && v.Verdict == Correct, v, err
}

func stateVerdict(ctx context.Context, c formatv0.Check, scene, state json.RawMessage) (SlotVerdict, error) {
	if c.Kind != formatv0.CheckKindState {
		return SlotVerdict{}, ErrNotState
	}
	if c.Predicate == nil {
		return SlotVerdict{}, errors.New("the state check has no predicate")
	}
	sceneValue, whole, err := starlarkOf(scene)
	switch {
	case err != nil:
		return SlotVerdict{}, fmt.Errorf("the scene: %w", err)
	case !whole:
		return SlotVerdict{}, errors.New("the scene holds a number that is no whole number, which no scene of a module holds")
	}
	if len(bytes.TrimSpace(state)) == 0 {
		return SlotVerdict{Verdict: Unreadable, Reason: Blank}, nil
	}
	stateValue, whole, err := starlarkOf(state)
	switch {
	case err != nil:
		return SlotVerdict{}, fmt.Errorf("the state: %w", err)
	case stateValue == starlark.None:
		return SlotVerdict{Verdict: Unreadable, Reason: Blank}, nil
	case !whole:
		return SlotVerdict{Verdict: Unchecked}, nil
	}
	result, err := sandbox.Eval(ctx, sandbox.Predicate, *c.Predicate, starlark.StringDict{sceneName: sceneValue, stateName: stateValue})
	switch {
	case sandbox.ContextDone(err):
		return SlotVerdict{}, err
	case err != nil:
		return SlotVerdict{Verdict: Unchecked}, nil
	case result == starlark.True:
		return SlotVerdict{Verdict: Correct}, nil
	case result == starlark.False:
		return SlotVerdict{Verdict: NotYet}, nil
	}
	return SlotVerdict{Verdict: Unchecked}, nil
}

// starlarkOf reads one JSON value into Starlark, as the format reads a scene and a state, and says
// whether every number in it is a whole number: when one is not, the value is not read further. An
// absent value is None.
func starlarkOf(data json.RawMessage) (starlark.Value, bool, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return starlark.None, true, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, false, fmt.Errorf("no JSON value: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, false, errors.New("no JSON value: more than one")
	}
	return fromJSON(value)
}

func fromJSON(value any) (starlark.Value, bool, error) {
	switch v := value.(type) {
	case nil:
		return starlark.None, true, nil
	case bool:
		return starlark.Bool(v), true, nil
	case string:
		return starlark.String(v), true, nil
	case json.Number:
		r, ok := new(big.Rat).SetString(string(v))
		if !ok || !r.IsInt() {
			return nil, false, nil
		}
		return starlark.MakeBigInt(r.Num()), true, nil
	case []any:
		list := make([]starlark.Value, 0, len(v))
		for _, member := range v {
			m, whole, err := fromJSON(member)
			if !whole || err != nil {
				return nil, whole, err
			}
			list = append(list, m)
		}
		return starlark.NewList(list), true, nil
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		slices.SortFunc(keys, byCodeUnits)
		dict := starlark.NewDict(len(keys))
		for _, key := range keys {
			m, whole, err := fromJSON(v[key])
			if !whole || err != nil {
				return nil, whole, err
			}
			if err := dict.SetKey(starlark.String(key), m); err != nil {
				return nil, false, err
			}
		}
		return dict, true, nil
	}
	return nil, false, fmt.Errorf("a value of the type %T, which JSON has none of", value)
}

// byCodeUnits orders two strings by their UTF-16 code units, as JavaScript and the format order the
// keys of an object.
func byCodeUnits(a, b string) int {
	x, y := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	return slices.Compare(x, y)
}
