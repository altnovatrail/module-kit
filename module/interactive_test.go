package module

import (
	"slices"
	"testing"

	"github.com/altnovatrail/spec/types/formatv0"
)

// A word of a step's statement takes mark and no other mark, and mark stands only on a word, in the
// marks expected and in the words for a wrong mark, where a word may take none too.
func TestStepPlacesWordMarks(t *testing.T) {
	horns := formatv0.PlaceID("horns")
	card := formatv0.PlaceID("A")
	wrongAs := func(m formatv0.WrongMarkMark) *formatv0.WrongMarkMark { return &m }
	stepOf := func(places []formatv0.ExpectedMark, wrong []formatv0.WrongMark) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{
			Statement: []formatv0.StepStatementPart{{Word: &horns}},
			Marks:     &formatv0.ExpectedMarks{Places: places, Wrong: wrong},
		}
	}
	pointers := func(step formatv0.WalkthroughStep) []string {
		c := checker{}
		c.stepPlaces("lessons/signs.yaml", step, []string{"steps", "0"})
		var out []string
		for _, b := range c.breaches {
			if b.Rule != RuleLessonStepPlaces {
				t.Fatalf("rule %s, not %s", b.Rule, RuleLessonStepPlaces)
			}
			out = append(out, b.Pointer)
		}
		return out
	}
	for _, tc := range []struct {
		name string
		step formatv0.WalkthroughStep
		want []string
	}{
		{"a word marked, a card crossed out, the words for both", stepOf(
			[]formatv0.ExpectedMark{{Place: &horns, Mark: formatv0.MarkMark}, {Place: &card, Mark: formatv0.MarkCrossOut}},
			[]formatv0.WrongMark{{Place: horns, Mark: wrongAs(formatv0.WrongMarkMarkNone)}, {Place: card, Mark: wrongAs(formatv0.WrongMarkMarkLoop)}, {Place: horns}},
		), nil},
		{"a loop expected on a word", stepOf([]formatv0.ExpectedMark{{Place: &horns, Mark: formatv0.MarkLoop}}, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"mark expected on a card", stepOf([]formatv0.ExpectedMark{{Place: &card, Mark: formatv0.MarkMark}}, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"a loop round a group with a word", stepOf([]formatv0.ExpectedMark{{Group: []formatv0.PlaceID{horns, card}, Mark: formatv0.MarkLoop}}, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"the words for crossing a word out, and for mark on a card", stepOf(
			[]formatv0.ExpectedMark{{Place: &horns, Mark: formatv0.MarkMark}},
			[]formatv0.WrongMark{{Place: horns, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}, {Place: card, Mark: wrongAs(formatv0.WrongMarkMarkMark)}},
		), []string{"#/steps/0/marks/wrong/0/mark", "#/steps/0/marks/wrong/1/mark"}},
	} {
		if got := pointers(tc.step); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}
