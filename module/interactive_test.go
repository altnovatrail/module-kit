package module

import (
	"slices"
	"strconv"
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

// On a step of tap a part takes the tap's marks alone — a cross, a ring, or ✓ and ✗ for a tap of tick —, in
// the marks expected and in the words for a wrong mark, while a word still takes mark; the marks the program lays stand only on such a step,
// each on a part that the marks expected do not name, once.
func TestStepPlacesTapMarks(t *testing.T) {
	horns := formatv0.PlaceID("horns")
	a, b := formatv0.PlaceID("A"), formatv0.PlaceID("B")
	crossOut := formatv0.ExpectedMarksTapCrossOut
	tick := formatv0.ExpectedMarksTapTick
	ring := formatv0.ExpectedMarksTapLoop
	wrongAs := func(m formatv0.WrongMarkMark) *formatv0.WrongMarkMark { return &m }
	stepOf := func(tap *formatv0.ExpectedMarksTap, places []formatv0.ExpectedMark, wrong []formatv0.WrongMark, lays []formatv0.LaidMark) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{
			Statement: []formatv0.StepStatementPart{{Word: &horns}},
			Marks:     &formatv0.ExpectedMarks{Tap: tap, Places: places, Wrong: wrong, Lays: lays},
		}
	}
	pointers := func(step formatv0.WalkthroughStep) []string {
		c := checker{}
		c.stepPlaces("lessons/signs.yaml", step, []string{"steps", "0"})
		var out []string
		for _, b := range c.breaches {
			out = append(out, b.Pointer)
		}
		return out
	}
	signs := formatv0.ExpectedMark{Place: &horns, Mark: formatv0.MarkMark}
	crossed := formatv0.ExpectedMark{Place: &a, Mark: formatv0.MarkCrossOut}
	for _, tc := range []struct {
		name string
		step formatv0.WalkthroughStep
		want []string
	}{
		{"a word marked, a card tapped, B laid, words for B tapped and A left", stepOf(&crossOut,
			[]formatv0.ExpectedMark{signs, crossed},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}, {Place: a, Mark: wrongAs(formatv0.WrongMarkMarkNone)}},
			[]formatv0.LaidMark{{Place: b, Mark: "loop"}}), nil},
		{"a loop expected on a part", stepOf(&crossOut, []formatv0.ExpectedMark{{Place: &a, Mark: formatv0.MarkLoop}}, nil, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"a loop round a group", stepOf(&crossOut, []formatv0.ExpectedMark{{Group: []formatv0.PlaceID{a, b}, Mark: formatv0.MarkLoop}}, nil, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"the words for a loop on a part", stepOf(&crossOut, []formatv0.ExpectedMark{crossed}, []formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkLoop)}}, nil), []string{"#/steps/0/marks/wrong/0/mark"}},
		{"cells ✓ and ✗ by a tap of tick, the words for ✓ where ✗ is due", stepOf(&tick,
			[]formatv0.ExpectedMark{{Place: &a, Mark: formatv0.MarkTick}, {Place: &b, Mark: formatv0.MarkCross}},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkTick)}, {Place: a, Mark: wrongAs(formatv0.WrongMarkMarkNone)}}, nil), nil},
		{"a cross out expected and its words on a step of tick", stepOf(&tick, []formatv0.ExpectedMark{crossed},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}}, nil),
			[]string{"#/steps/0/marks/places/0/mark", "#/steps/0/marks/wrong/0/mark"}},
		{"rings on two cards by a tap of loop, the words for a ring and for one missing", stepOf(&ring,
			[]formatv0.ExpectedMark{{Place: &a, Mark: formatv0.MarkLoop}, {Place: &b, Mark: formatv0.MarkLoop}},
			[]formatv0.WrongMark{{Place: "C", Mark: wrongAs(formatv0.WrongMarkMarkLoop)}, {Place: a, Mark: wrongAs(formatv0.WrongMarkMarkNone)}}, nil), nil},
		{"a cross out expected and its words on a step of loop", stepOf(&ring, []formatv0.ExpectedMark{crossed},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}}, nil),
			[]string{"#/steps/0/marks/places/0/mark", "#/steps/0/marks/wrong/0/mark"}},
		{"a ring round a group on a step of loop", stepOf(&ring, []formatv0.ExpectedMark{{Group: []formatv0.PlaceID{a, b}, Mark: formatv0.MarkLoop}}, nil, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"✓ expected on a step of cross_out", stepOf(&crossOut, []formatv0.ExpectedMark{{Place: &a, Mark: formatv0.MarkTick}}, nil, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"a ring laid on a step of loop", stepOf(&ring, []formatv0.ExpectedMark{{Place: &a, Mark: formatv0.MarkLoop}}, nil, []formatv0.LaidMark{{Place: b, Mark: "loop"}}), []string{"#/steps/0/marks/lays/0"}},
		{"a mark laid with no tap", stepOf(nil, []formatv0.ExpectedMark{crossed}, nil, []formatv0.LaidMark{{Place: b, Mark: "loop"}}), []string{"#/steps/0/marks/lays/0"}},
		{"a mark laid on a place expected, on a word and twice", stepOf(&crossOut, []formatv0.ExpectedMark{signs, crossed}, nil,
			[]formatv0.LaidMark{{Place: a, Mark: "loop"}, {Place: horns, Mark: "loop"}, {Place: b, Mark: "loop"}, {Place: b, Mark: "loop"}}),
			[]string{"#/steps/0/marks/lays/0/place", "#/steps/0/marks/lays/1/place", "#/steps/0/marks/lays/3/place"}},
	} {
		if got := pointers(tc.step); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The marks an earlier step of a stage expects or lays stay for it: a later step that does not
// ignore others expects each again, on the same place or group, while another stage starts afresh.
func TestStepPlacesStayForTheStage(t *testing.T) {
	horns, a, b := formatv0.PlaceID("horns"), formatv0.PlaceID("A"), formatv0.PlaceID("B")
	crossOut, tick := formatv0.ExpectedMarksTapCrossOut, formatv0.ExpectedMarksTapTick
	ignored := formatv0.ExpectedMarksOthersIgnored
	word := formatv0.ExpectedMark{Place: &horns, Mark: formatv0.MarkMark}
	crossed := formatv0.ExpectedMark{Place: &a, Mark: formatv0.MarkCrossOut}
	cell := formatv0.PlaceID("cell:A:horns")
	stepOf := func(stage formatv0.WalkthroughStepStage, marks *formatv0.ExpectedMarks) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{Stage: stage, Statement: []formatv0.StepStatementPart{{Word: &horns}}, Marks: marks}
	}
	pointers := func(steps ...formatv0.WalkthroughStep) []string {
		c := checker{}
		stays := map[formatv0.WalkthroughStepStage]map[string]string{}
		for n, step := range steps {
			c.stays("lessons/signs.yaml", step, []string{"steps", strconv.Itoa(n)}, stays)
		}
		var out []string
		for _, b := range c.breaches {
			out = append(out, b.Pointer)
		}
		return out
	}
	first := stepOf("key", &formatv0.ExpectedMarks{Places: []formatv0.ExpectedMark{word}})
	sift := stepOf("key", &formatv0.ExpectedMarks{Tap: &crossOut, Places: []formatv0.ExpectedMark{word, crossed}, Lays: []formatv0.LaidMark{{Place: b, Mark: "loop"}}})
	for _, tc := range []struct {
		name  string
		steps []formatv0.WalkthroughStep
		want  []string
	}{
		{"the word, then the word and a card crossed", []formatv0.WalkthroughStep{first, sift}, nil},
		{"the word dropped on the next step", []formatv0.WalkthroughStep{first, stepOf("key", &formatv0.ExpectedMarks{Tap: &crossOut, Places: []formatv0.ExpectedMark{crossed}})}, []string{"#/steps/1/marks/places"}},
		{"the ring laid dropped on the next step", []formatv0.WalkthroughStep{sift, stepOf("key", &formatv0.ExpectedMarks{Places: []formatv0.ExpectedMark{word, crossed}})}, []string{"#/steps/1/marks/places"}},
		{"the table's cells, others ignored", []formatv0.WalkthroughStep{sift, stepOf("key", &formatv0.ExpectedMarks{Tap: &tick, Others: &ignored, Places: []formatv0.ExpectedMark{{Place: &cell, Mark: formatv0.MarkTick}}})}, nil},
		{"another stage afresh", []formatv0.WalkthroughStep{sift, stepOf("fork", &formatv0.ExpectedMarks{Places: []formatv0.ExpectedMark{{Place: &b, Mark: formatv0.MarkLoop}}})}, nil},
	} {
		if got := pointers(tc.steps...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}
