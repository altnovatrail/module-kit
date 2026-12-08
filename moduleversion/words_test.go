package moduleversion

import (
	"encoding/json"
	"testing"

	"github.com/altnovatrail/spec/types/formatv0"
)

// A widget's JSON that no canonical text writes, with a number that is no whole number, is compared
// as encoding/json writes it.
func TestTextOfUnwritable(t *testing.T) {
	widget := formatv0.Widget{Kind: "cells", SceneSchema: 1, Scene: json.RawMessage(`{"a":0.5}`)}
	if got := textOf(widget); got != `{"kind":"cells","scene_schema":1,"scene":{"a":0.5}}` {
		t.Errorf("textOf gives %s", got)
	}
}

// The words of an interactive segment — a step's texts, the words of each wrong mark and state and
// otherwise, the text and feedback of each option of a fork — are left out; all else stays.
func TestBeyondWords(t *testing.T) {
	segment := func(words string, mark formatv0.Mark) formatv0.Interactive {
		text := formatv0.Text(words)
		place := formatv0.PlaceID("a")
		return formatv0.Interactive{Kind: "cards", SceneSchema: 1, Scenes: map[formatv0.WidgetName]formatv0.InteractiveScene{"s": {Scene: json.RawMessage(`{}`)}},
			Walkthrough: formatv0.Walkthrough{Steps: []formatv0.WalkthroughStep{{
				Stage: "key", Statement: []formatv0.StepStatementPart{{Text: text, Word: &place}}, Instruction: &text, Lines: []formatv0.Text{text},
				LeadingQuestion: &text, Praise: &text, View: formatv0.StepView{Scene: "s", Moves: []json.RawMessage{}},
				Marks: &formatv0.ExpectedMarks{Places: []formatv0.ExpectedMark{{Place: &place, Mark: mark}}, Wrong: []formatv0.WrongMark{{Place: place, Text: text}}, Otherwise: text},
				State: &formatv0.ExpectedState{State: json.RawMessage(`{}`), Wrong: []formatv0.WrongState{{State: json.RawMessage(`[]`), Text: text}}, Otherwise: text},
				Fork:  &formatv0.Fork{Options: []formatv0.ForkOption{{Text: text, Feedback: &text}}},
			}}},
		}
	}
	if beyondWords(segment("one", formatv0.MarkLoop)) != beyondWords(segment("two", formatv0.MarkLoop)) {
		t.Error("a change of words alone changes the segment beyond its words")
	}
	if beyondWords(segment("one", formatv0.MarkLoop)) == beyondWords(segment("one", formatv0.MarkTick)) {
		t.Error("a change of the mark expected leaves the segment beyond its words the same")
	}
}
