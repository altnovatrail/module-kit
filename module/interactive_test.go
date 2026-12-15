package module

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"github.com/altnovatrail/spec/types/formatv0"
)

// stepBreaches is the pointers of the breaches of lesson.step-places that one step gives.
func stepBreaches(t *testing.T, step formatv0.WalkthroughStep) []string {
	t.Helper()
	return stepBreachesAfter(t, step, nil)
}

// stepBreachesAfter is the same for a step after earlier steps of its stage, which expect or lay
// the marks of earlier on their places.
func stepBreachesAfter(t *testing.T, step formatv0.WalkthroughStep, earlier map[formatv0.PlaceID]string) []string {
	t.Helper()
	c := checker{}
	c.stepPlaces("lessons/signs.yaml", step, []string{"steps", "0"}, earlier, nil)
	var out []string
	for _, b := range c.breaches {
		if b.Rule != RuleLessonStepPlaces {
			t.Fatalf("rule %s, not %s", b.Rule, RuleLessonStepPlaces)
		}
		out = append(out, b.Pointer)
	}
	return out
}

// A word of a step's statement takes mark and no other mark, in the marks expected and in the words
// for a wrong mark, where a word may take none too; a step of no tap expects marks on words alone,
// in either.
func TestStepPlacesWordMarks(t *testing.T) {
	horns, other := formatv0.PlaceID("horns"), formatv0.PlaceID("tail")
	card := formatv0.PlaceID("A")
	wrongAs := func(m formatv0.WrongMarkMark) *formatv0.WrongMarkMark { return &m }
	stepOf := func(places []formatv0.ExpectedMark, wrong []formatv0.WrongMark) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{
			Statement: []formatv0.StepStatementPart{{Word: &horns}, {Word: &other}},
			Marks:     &formatv0.ExpectedMarks{Places: places, Wrong: wrong},
		}
	}
	for _, tc := range []struct {
		name string
		step formatv0.WalkthroughStep
		want []string
	}{
		{"two words marked, the words for one missing, for one marked and for any", stepOf(
			[]formatv0.ExpectedMark{{Place: horns, Mark: formatv0.MarkMark}},
			[]formatv0.WrongMark{{Place: horns, Mark: wrongAs(formatv0.WrongMarkMarkNone)}, {Place: other, Mark: wrongAs(formatv0.WrongMarkMarkMark)}, {Place: horns}},
		), nil},
		{"a word twice", stepOf([]formatv0.ExpectedMark{{Place: horns, Mark: formatv0.MarkMark}, {Place: horns, Mark: formatv0.MarkMark}}, nil), []string{"#/steps/0/marks/places/1"}},
		{"a loop expected on a word", stepOf([]formatv0.ExpectedMark{{Place: horns, Mark: formatv0.MarkLoop}}, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"mark expected on a card", stepOf([]formatv0.ExpectedMark{{Place: card, Mark: formatv0.MarkMark}}, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"a card crossed out with no tap", stepOf([]formatv0.ExpectedMark{{Place: card, Mark: formatv0.MarkCrossOut}}, nil), []string{"#/steps/0/marks/places/0/place"}},
		{"the words for a card, whatever its mark, with no tap", stepOf(
			[]formatv0.ExpectedMark{{Place: horns, Mark: formatv0.MarkMark}},
			[]formatv0.WrongMark{{Place: card}, {Place: card, Mark: wrongAs(formatv0.WrongMarkMarkNone)}, {Place: card, Mark: wrongAs(formatv0.WrongMarkMarkLoop)}},
		), []string{"#/steps/0/marks/wrong/0/place", "#/steps/0/marks/wrong/1/place", "#/steps/0/marks/wrong/2/place"}},
		{"the words for crossing a word out", stepOf(
			[]formatv0.ExpectedMark{{Place: horns, Mark: formatv0.MarkMark}},
			[]formatv0.WrongMark{{Place: horns, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}},
		), []string{"#/steps/0/marks/wrong/0/mark"}},
	} {
		if got := stepBreaches(t, tc.step); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// On a step of tap a part of tap_on takes the tap's marks alone — a cross, a ring, or ✓ and ✗ for a
// tap of tick —, in the marks expected and in the words for a wrong mark, while a word still takes
// mark; the marks the program lays stand only on a step of cross_out or tick, each on a part that the
// marks expected do not name, once.
func TestStepPlacesTapMarks(t *testing.T) {
	horns := formatv0.PlaceID("horns")
	a, b := formatv0.PlaceID("A"), formatv0.PlaceID("B")
	crossOut := formatv0.ExpectedMarksTapCrossOut
	tick := formatv0.ExpectedMarksTapTick
	ring := formatv0.ExpectedMarksTapLoop
	ignored := formatv0.ExpectedMarksOthersIgnored
	wrongAs := func(m formatv0.WrongMarkMark) *formatv0.WrongMarkMark { return &m }
	stepOf := func(tap *formatv0.ExpectedMarksTap, places []formatv0.ExpectedMark, wrong []formatv0.WrongMark, lays []formatv0.LaidMark) formatv0.WalkthroughStep {
		marks := &formatv0.ExpectedMarks{Tap: tap, Places: places, Wrong: wrong, Lays: lays}
		if tap != nil {
			marks.TapOn = []formatv0.PlaceID{a, b, "C"}
		}
		return formatv0.WalkthroughStep{Statement: []formatv0.StepStatementPart{{Word: &horns}}, Marks: marks}
	}
	signs := formatv0.ExpectedMark{Place: horns, Mark: formatv0.MarkMark}
	crossed := formatv0.ExpectedMark{Place: a, Mark: formatv0.MarkCrossOut}
	for _, tc := range []struct {
		name string
		step formatv0.WalkthroughStep
		want []string
	}{
		{"a word marked, a card tapped, B laid, words for B tapped and A left", stepOf(&crossOut,
			[]formatv0.ExpectedMark{signs, crossed},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}, {Place: a, Mark: wrongAs(formatv0.WrongMarkMarkNone)}},
			[]formatv0.LaidMark{{Place: b, Mark: "loop"}}), nil},
		{"a loop expected on a part", stepOf(&crossOut, []formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkLoop}}, nil, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"mark expected on a part on a step of tap", stepOf(&crossOut, []formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkMark}}, nil, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"the words for a loop on a part", stepOf(&crossOut, []formatv0.ExpectedMark{crossed}, []formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkLoop)}}, nil), []string{"#/steps/0/marks/wrong/0/mark"}},
		{"cells ✓ and ✗ by a tap of tick, the words for ✓ where ✗ is due", stepOf(&tick,
			[]formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkTick}, {Place: b, Mark: formatv0.MarkCross}},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkTick)}, {Place: a, Mark: wrongAs(formatv0.WrongMarkMarkNone)}}, nil), nil},
		{"a cross out expected and its words on a step of tick", stepOf(&tick, []formatv0.ExpectedMark{crossed},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}}, nil),
			[]string{"#/steps/0/marks/places/0/mark", "#/steps/0/marks/wrong/0/mark"}},
		{"rings on two cards by a tap of loop, the words for a ring and for one missing", stepOf(&ring,
			[]formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkLoop}, {Place: b, Mark: formatv0.MarkLoop}},
			[]formatv0.WrongMark{{Place: "C", Mark: wrongAs(formatv0.WrongMarkMarkLoop)}, {Place: a, Mark: wrongAs(formatv0.WrongMarkMarkNone)}}, nil), nil},
		{"a cross out expected and its words on a step of loop", stepOf(&ring, []formatv0.ExpectedMark{crossed},
			[]formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkCrossOut)}}, nil),
			[]string{"#/steps/0/marks/places/0/mark", "#/steps/0/marks/wrong/0/mark"}},
		{"✓ expected on a step of cross_out", stepOf(&crossOut, []formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkTick}}, nil, nil), []string{"#/steps/0/marks/places/0/mark"}},
		{"a ring laid on a step of loop", stepOf(&ring, []formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkLoop}}, nil, []formatv0.LaidMark{{Place: b, Mark: "loop"}}), []string{"#/steps/0/marks/lays/0"}},
		{"a mark laid with no tap", stepOf(nil, []formatv0.ExpectedMark{signs}, nil, []formatv0.LaidMark{{Place: b, Mark: "loop"}}), []string{"#/steps/0/marks/lays/0"}},
		{"a mark laid on a place expected, on a word and twice", stepOf(&crossOut, []formatv0.ExpectedMark{signs, crossed}, nil,
			[]formatv0.LaidMark{{Place: a, Mark: "loop"}, {Place: horns, Mark: "loop"}, {Place: b, Mark: "loop"}, {Place: b, Mark: "loop"}}),
			[]string{"#/steps/0/marks/lays/0/place", "#/steps/0/marks/lays/1/place", "#/steps/0/marks/lays/3/place"}},
		{"a word among the parts that take a tap", func() formatv0.WalkthroughStep {
			step := stepOf(&crossOut, []formatv0.ExpectedMark{signs, crossed}, nil, nil)
			step.Marks.TapOn = []formatv0.PlaceID{a, horns}
			return step
		}(), []string{"#/steps/0/marks/tap_on/1"}},
		{"others ignored, the words for a place not expected", func() formatv0.WalkthroughStep {
			step := stepOf(&tick, []formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkTick}}, []formatv0.WrongMark{{Place: b, Mark: wrongAs(formatv0.WrongMarkMarkTick)}}, nil)
			step.Marks.Others = &ignored
			return step
		}(), []string{"#/steps/0/marks/wrong/0/place"}},
	} {
		if got := stepBreaches(t, tc.step); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The marks an earlier step of a stage expects or lays stay for it: a later step that does not
// ignore others expects each again, on the same place, while another stage starts afresh.
func TestStepPlacesStayForTheStage(t *testing.T) {
	horns, a, b := formatv0.PlaceID("horns"), formatv0.PlaceID("A"), formatv0.PlaceID("B")
	crossOut, tick, ring := formatv0.ExpectedMarksTapCrossOut, formatv0.ExpectedMarksTapTick, formatv0.ExpectedMarksTapLoop
	ignored := formatv0.ExpectedMarksOthersIgnored
	word := formatv0.ExpectedMark{Place: horns, Mark: formatv0.MarkMark}
	crossed := formatv0.ExpectedMark{Place: a, Mark: formatv0.MarkCrossOut}
	cell := formatv0.PlaceID("cell:A:horns")
	stepOf := func(stage formatv0.WalkthroughStepStage, marks *formatv0.ExpectedMarks) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{Stage: stage, Statement: []formatv0.StepStatementPart{{Word: &horns}}, Marks: marks}
	}
	pointers := func(steps ...formatv0.WalkthroughStep) []string {
		c := checker{}
		stays := map[formatv0.WalkthroughStepStage]map[formatv0.PlaceID]string{}
		chosen := map[formatv0.WalkthroughStepStage]map[formatv0.PlaceID]bool{}
		for n, step := range steps {
			c.stays("lessons/signs.yaml", step, []string{"steps", strconv.Itoa(n)}, stays, chosen)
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
		{"the ring laid dropped on the next step", []formatv0.WalkthroughStep{sift, stepOf("key", &formatv0.ExpectedMarks{Tap: &crossOut, Places: []formatv0.ExpectedMark{word, crossed}})}, []string{"#/steps/1/marks/places"}},
		{"the table's cells, others ignored", []formatv0.WalkthroughStep{sift, stepOf("key", &formatv0.ExpectedMarks{Tap: &tick, Others: &ignored, Places: []formatv0.ExpectedMark{{Place: cell, Mark: formatv0.MarkTick}}})}, nil},
		{"another stage afresh", []formatv0.WalkthroughStep{sift, stepOf("fork", &formatv0.ExpectedMarks{Tap: &ring, Places: []formatv0.ExpectedMark{{Place: b, Mark: formatv0.MarkLoop}}})}, nil},
	} {
		if got := pointers(tc.steps...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A step of no tap names a part only where the part's mark stays from an earlier step of its stage —
// in the marks expected, that very mark —, as no stroke on a part is read.
func TestStepPlacesStayedPartWithoutTap(t *testing.T) {
	horns, c, d := formatv0.PlaceID("horns"), formatv0.PlaceID("C"), formatv0.PlaceID("D")
	crossOut := formatv0.ExpectedMarksTapCrossOut
	wrongAs := func(m formatv0.WrongMarkMark) *formatv0.WrongMarkMark { return &m }
	word := formatv0.ExpectedMark{Place: horns, Mark: formatv0.MarkMark}
	stepOf := func(marks formatv0.ExpectedMarks) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{Stage: "key", Statement: []formatv0.StepStatementPart{{Word: &horns}}, View: formatv0.StepView{Scene: "s"}, Marks: &marks}
	}
	tapped := stepOf(formatv0.ExpectedMarks{Tap: &crossOut, TapOn: []formatv0.PlaceID{c}, Places: []formatv0.ExpectedMark{{Place: c, Mark: formatv0.MarkCrossOut}}})
	pointers := func(later formatv0.WalkthroughStep) []string {
		lesson := formatv0.Lesson{Segments: []formatv0.Segment{{Interactive: &formatv0.Interactive{
			Scenes:      map[formatv0.WidgetName]formatv0.InteractiveScene{"s": {}},
			Walkthrough: formatv0.Walkthrough{Steps: []formatv0.WalkthroughStep{tapped, later}},
		}}}}
		ch := checker{}
		ch.interactive("lessons/signs.yaml", lesson)
		var out []string
		for _, b := range ch.breaches {
			out = append(out, b.Pointer)
		}
		return out
	}
	for _, tc := range []struct {
		name  string
		later formatv0.WalkthroughStep
		want  []string
	}{
		{"the word marked, C crossed out still, the words for C", stepOf(formatv0.ExpectedMarks{
			Places: []formatv0.ExpectedMark{word, {Place: c, Mark: formatv0.MarkCrossOut}},
			Wrong:  []formatv0.WrongMark{{Place: c, Mark: wrongAs(formatv0.WrongMarkMarkNone)}},
		}), nil},
		{"D crossed out, which no earlier step taps", stepOf(formatv0.ExpectedMarks{
			Places: []formatv0.ExpectedMark{word, {Place: c, Mark: formatv0.MarkCrossOut}, {Place: d, Mark: formatv0.MarkCrossOut}},
		}), []string{"#/segments/0/interactive/walkthrough/steps/1/marks/places/2/place"}},
		{"C expected with a ring it never had", stepOf(formatv0.ExpectedMarks{
			Places: []formatv0.ExpectedMark{word, {Place: c, Mark: formatv0.MarkLoop}},
		}), []string{"#/segments/0/interactive/walkthrough/steps/1/marks/places/1/place", "#/segments/0/interactive/walkthrough/steps/1/marks/places"}},
	} {
		if got := pointers(tc.later); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A tap puts a bar or a hop on a part of tap_on, a part outside it only with a mark
// that stays — in the words for a wrong mark only where the marks expected name it —, no part of
// tap_on that holds a mark that stays, and a single choice that expects a ring on a part of tap_on,
// has no words for an option left unringed, by none or by no mark, and may have words for a ring on another option, others
// ignored too.
func TestStepPlacesTaps(t *testing.T) {
	horns := formatv0.PlaceID("horns")
	gap, next, bead := formatv0.PlaceID("3-4"), formatv0.PlaceID("6-7"), formatv0.PlaceID("3")
	bar, hop, ring, tick := formatv0.ExpectedMarksTapBar, formatv0.ExpectedMarksTapHop, formatv0.ExpectedMarksTapLoop, formatv0.ExpectedMarksTapTick
	one := formatv0.ExpectedMarksPickOne
	ignored := formatv0.ExpectedMarksOthersIgnored
	wrongAs := func(m formatv0.WrongMarkMark) *formatv0.WrongMarkMark { return &m }
	stepOf := func(marks formatv0.ExpectedMarks) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{Statement: []formatv0.StepStatementPart{{Word: &horns}}, Marks: &marks}
	}
	ringed := map[formatv0.PlaceID]string{bead: "loop"}
	for _, tc := range []struct {
		name    string
		step    formatv0.WalkthroughStep
		earlier map[formatv0.PlaceID]string
		want    []string
	}{
		{"bars in two gaps, the ring round the bead before them again, the words for a bar and for one missing", stepOf(formatv0.ExpectedMarks{
			Tap: &bar, TapOn: []formatv0.PlaceID{gap, next},
			Places: []formatv0.ExpectedMark{{Place: gap, Mark: formatv0.MarkBar}, {Place: next, Mark: formatv0.MarkBar}, {Place: bead, Mark: formatv0.MarkLoop}},
			Wrong:  []formatv0.WrongMark{{Place: gap, Mark: wrongAs(formatv0.WrongMarkMarkNone)}, {Place: next, Mark: wrongAs(formatv0.WrongMarkMarkBar)}, {Place: bead, Mark: wrongAs(formatv0.WrongMarkMarkNone)}},
		}), ringed, nil},
		{"a hop over a gap", stepOf(formatv0.ExpectedMarks{Tap: &hop, TapOn: []formatv0.PlaceID{gap}, Places: []formatv0.ExpectedMark{{Place: gap, Mark: formatv0.MarkHop}}}), nil, nil},
		{"a loop expected on a gap of bars, a hop in the words", stepOf(formatv0.ExpectedMarks{
			Tap: &bar, TapOn: []formatv0.PlaceID{gap},
			Places: []formatv0.ExpectedMark{{Place: gap, Mark: formatv0.MarkLoop}},
			Wrong:  []formatv0.WrongMark{{Place: gap, Mark: wrongAs(formatv0.WrongMarkMarkHop)}},
		}), nil, []string{"#/steps/0/marks/places/0/mark", "#/steps/0/marks/wrong/0/mark"}},
		{"a bar outside tap_on, expected and in the words", stepOf(formatv0.ExpectedMarks{
			Tap: &bar, TapOn: []formatv0.PlaceID{gap},
			Places: []formatv0.ExpectedMark{{Place: next, Mark: formatv0.MarkBar}},
			Wrong:  []formatv0.WrongMark{{Place: "7-8", Mark: wrongAs(formatv0.WrongMarkMarkBar)}},
		}), nil, []string{"#/steps/0/marks/places/0/place", "#/steps/0/marks/wrong/0/place"}},
		{"the words for the ring that stays, which the step does not expect", stepOf(formatv0.ExpectedMarks{
			Tap: &bar, TapOn: []formatv0.PlaceID{gap}, Others: &ignored,
			Places: []formatv0.ExpectedMark{{Place: gap, Mark: formatv0.MarkBar}},
			Wrong:  []formatv0.WrongMark{{Place: bead, Mark: wrongAs(formatv0.WrongMarkMarkNone)}},
		}), ringed, []string{"#/steps/0/marks/wrong/0/place"}},
		{"a ringed bead takes a tap again", stepOf(formatv0.ExpectedMarks{
			Tap: &ring, TapOn: []formatv0.PlaceID{bead, "4"},
			Places: []formatv0.ExpectedMark{{Place: bead, Mark: formatv0.MarkLoop}, {Place: "4", Mark: formatv0.MarkLoop}},
		}), ringed, []string{"#/steps/0/marks/tap_on/0"}},
		{"a bar laid", stepOf(formatv0.ExpectedMarks{
			Tap: &bar, TapOn: []formatv0.PlaceID{gap}, Places: []formatv0.ExpectedMark{{Place: gap, Mark: formatv0.MarkBar}},
			Lays: []formatv0.LaidMark{{Place: next, Mark: "loop"}},
		}), nil, []string{"#/steps/0/marks/lays/0"}},
		{"a single choice of two right, the words for the other option, others ignored", stepOf(formatv0.ExpectedMarks{
			Tap: &ring, Pick: &one, TapOn: []formatv0.PlaceID{"a", "b", "c"}, Others: &ignored,
			Places: []formatv0.ExpectedMark{{Place: "a", Mark: formatv0.MarkLoop}, {Place: "b", Mark: formatv0.MarkLoop}},
			Wrong:  []formatv0.WrongMark{{Place: "c", Mark: wrongAs(formatv0.WrongMarkMarkLoop)}},
		}), nil, nil},
		{"a single choice with no ring right, and the words for one left unringed", stepOf(formatv0.ExpectedMarks{
			Tap: &ring, Pick: &one, TapOn: []formatv0.PlaceID{"a", "b"},
			Places: []formatv0.ExpectedMark{{Place: horns, Mark: formatv0.MarkMark}},
			Wrong:  []formatv0.WrongMark{{Place: "a", Mark: wrongAs(formatv0.WrongMarkMarkNone)}},
		}), nil, []string{"#/steps/0/marks/places", "#/steps/0/marks/wrong/0/mark"}},
		{"a single choice, the words with no mark for its option", stepOf(formatv0.ExpectedMarks{
			Tap: &ring, Pick: &one, TapOn: []formatv0.PlaceID{"a", "b"},
			Places: []formatv0.ExpectedMark{{Place: "b", Mark: formatv0.MarkLoop}},
			Wrong:  []formatv0.WrongMark{{Place: "a"}, {Place: "b"}},
		}), nil, []string{"#/steps/0/marks/wrong/1"}},
		{"✗ on a cell of tick, others ignored, words for a cell not expected", stepOf(formatv0.ExpectedMarks{
			Tap: &tick, TapOn: []formatv0.PlaceID{"a", "b"}, Others: &ignored,
			Places: []formatv0.ExpectedMark{{Place: "a", Mark: formatv0.MarkCross}},
			Wrong:  []formatv0.WrongMark{{Place: "b", Mark: wrongAs(formatv0.WrongMarkMarkTick)}},
		}), nil, []string{"#/steps/0/marks/wrong/0/place"}},
	} {
		if got := stepBreachesAfter(t, tc.step, tc.earlier); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// After a step that leaves a part's fixed mark to the learner — a single choice of more than one
// option, or a tap ignoring others on the parts of its tap_on it does not name —, a later step of
// its stage names no such part, in the marks expected, the words, tap_on or the marks laid, a word of
// its own aside, and ignores others; a single choice of one option, a tap that judges every other
// part, and another stage leave nothing to the learner.
func TestStepPlacesLearnersChoice(t *testing.T) {
	a, b, c := formatv0.PlaceID("A"), formatv0.PlaceID("B"), formatv0.PlaceID("C")
	ring, crossOut := formatv0.ExpectedMarksTapLoop, formatv0.ExpectedMarksTapCrossOut
	one, ignored := formatv0.ExpectedMarksPickOne, formatv0.ExpectedMarksOthersIgnored
	loop := func(id formatv0.PlaceID) formatv0.ExpectedMark {
		return formatv0.ExpectedMark{Place: id, Mark: formatv0.MarkLoop}
	}
	cross := func(id formatv0.PlaceID) formatv0.ExpectedMark {
		return formatv0.ExpectedMark{Place: id, Mark: formatv0.MarkCrossOut}
	}
	stepOf := func(stage formatv0.WalkthroughStepStage, marks formatv0.ExpectedMarks, words ...formatv0.PlaceID) formatv0.WalkthroughStep {
		var statement []formatv0.StepStatementPart
		for _, word := range words {
			statement = append(statement, formatv0.StepStatementPart{Word: &word})
		}
		return formatv0.WalkthroughStep{Stage: stage, Statement: statement, View: formatv0.StepView{Scene: "s"}, Marks: &marks}
	}
	either := stepOf("key", formatv0.ExpectedMarks{Tap: &ring, Pick: &one, TapOn: []formatv0.PlaceID{a, b, c}, Places: []formatv0.ExpectedMark{loop(a), loop(b)}})
	onlyA := stepOf("key", formatv0.ExpectedMarks{Tap: &ring, Pick: &one, TapOn: []formatv0.PlaceID{a, b, c}, Others: &ignored, Places: []formatv0.ExpectedMark{loop(a)}})
	crossC := func(places []formatv0.ExpectedMark, others *formatv0.ExpectedMarksOthers) formatv0.WalkthroughStep {
		return stepOf("key", formatv0.ExpectedMarks{Tap: &crossOut, TapOn: []formatv0.PlaceID{c}, Others: others, Places: append(places, cross(c))})
	}
	sift := func(others *formatv0.ExpectedMarksOthers, tapOn ...formatv0.PlaceID) formatv0.WalkthroughStep {
		return stepOf("key", formatv0.ExpectedMarks{Tap: &crossOut, TapOn: tapOn, Others: others, Places: []formatv0.ExpectedMark{cross(c)}})
	}
	pointers := func(steps ...formatv0.WalkthroughStep) []string {
		lesson := formatv0.Lesson{Segments: []formatv0.Segment{{Interactive: &formatv0.Interactive{
			Scenes:      map[formatv0.WidgetName]formatv0.InteractiveScene{"s": {}},
			Walkthrough: formatv0.Walkthrough{Steps: steps},
		}}}}
		ch := checker{}
		ch.interactive("lessons/signs.yaml", lesson)
		var out []string
		for _, br := range ch.breaches {
			out = append(out, br.Pointer)
		}
		return out
	}
	later := "#/segments/0/interactive/walkthrough/steps/1/marks/"
	for _, tc := range []struct {
		name  string
		steps []formatv0.WalkthroughStep
		want  []string
	}{
		{"a choice of two, then a step that names neither and ignores others", []formatv0.WalkthroughStep{either, crossC(nil, &ignored)}, nil},
		{"a choice of two, then a step that does not ignore others", []formatv0.WalkthroughStep{either, crossC(nil, nil)}, []string{later + "others"}},
		{"a choice of two, then a step that expects the ring on both", []formatv0.WalkthroughStep{either, crossC([]formatv0.ExpectedMark{loop(a), loop(b)}, &ignored)}, []string{later + "places/0/place", later + "places/1/place"}},
		{"a choice of two, then the words for one, a ring laid on the other", []formatv0.WalkthroughStep{either, stepOf("key", formatv0.ExpectedMarks{
			Tap: &crossOut, TapOn: []formatv0.PlaceID{c}, Others: &ignored, Places: []formatv0.ExpectedMark{cross(c)},
			Wrong: []formatv0.WrongMark{{Place: b}}, Lays: []formatv0.LaidMark{{Place: a, Mark: "loop"}},
		})}, []string{later + "wrong/0/place", later + "lays/0/place"}},
		{"a choice of two, then a word of the step named as an option", []formatv0.WalkthroughStep{either, stepOf("key", formatv0.ExpectedMarks{
			Tap: &crossOut, TapOn: []formatv0.PlaceID{c}, Others: &ignored, Places: []formatv0.ExpectedMark{{Place: a, Mark: formatv0.MarkMark}, cross(c)},
		}, a)}, nil},
		{"a choice of one, then its ring expected again", []formatv0.WalkthroughStep{onlyA, crossC([]formatv0.ExpectedMark{loop(a)}, nil)}, nil},
		{"a tap ignoring others, then a tap on a part it left", []formatv0.WalkthroughStep{sift(&ignored, a, b, c), stepOf("key", formatv0.ExpectedMarks{
			Tap: &crossOut, TapOn: []formatv0.PlaceID{a}, Others: &ignored, Places: []formatv0.ExpectedMark{cross(a), cross(c)},
		})}, []string{later + "tap_on/0", later + "places/0/place"}},
		{"a tap ignoring others, then a step that does not", []formatv0.WalkthroughStep{sift(&ignored, a, b, c), stepOf("key", formatv0.ExpectedMarks{Places: []formatv0.ExpectedMark{cross(c)}})}, []string{later + "others"}},
		{"a tap that judges every other part, then a tap on one", []formatv0.WalkthroughStep{sift(nil, a, b, c), stepOf("key", formatv0.ExpectedMarks{
			Tap: &crossOut, TapOn: []formatv0.PlaceID{a}, Places: []formatv0.ExpectedMark{cross(a), cross(c)},
		})}, nil},
		{"a tap ignoring others that names its one part, then a tap on another", []formatv0.WalkthroughStep{sift(&ignored, c), stepOf("key", formatv0.ExpectedMarks{
			Tap: &crossOut, TapOn: []formatv0.PlaceID{a}, Places: []formatv0.ExpectedMark{cross(a), cross(c)},
		})}, nil},
		{"a choice of two, then another stage afresh", []formatv0.WalkthroughStep{either, stepOf("box", formatv0.ExpectedMarks{Tap: &ring, TapOn: []formatv0.PlaceID{a}, Places: []formatv0.ExpectedMark{loop(a)}})}, nil},
	} {
		if got := pointers(tc.steps...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A trap marks a mistake: a right option of a fork that is a trap breaks lesson.trap-wrong, and so
// does an entry of the wrong states that is the state expected as JSON, whatever the order of its
// keys or the sign of a zero; a trap on a wrong option or a wrong state, and an entry equal to the
// state expected that is no trap, do not.
func TestTrapWrong(t *testing.T) {
	yes, no := true, false
	breaches := func(step formatv0.WalkthroughStep) []string {
		t.Helper()
		c := checker{}
		c.trapWrong("lessons/signs.yaml", step, []string{"steps", "0"})
		var out []string
		for _, b := range c.breaches {
			if b.Rule != RuleLessonTrapWrong {
				t.Fatalf("rule %s, not %s", b.Rule, RuleLessonTrapWrong)
			}
			out = append(out, b.Pointer)
		}
		return out
	}
	fork := func(options ...formatv0.ForkOption) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{Stage: "fork", Fork: &formatv0.Fork{Options: options}}
	}
	state := func(expected string, wrong ...formatv0.WrongState) formatv0.WalkthroughStep {
		return formatv0.WalkthroughStep{Stage: "recognize", State: &formatv0.ExpectedState{State: json.RawMessage(expected), Wrong: wrong}}
	}
	wrong := func(s string, trap *bool) formatv0.WrongState {
		return formatv0.WrongState{State: json.RawMessage(s), Text: "No.", Trap: trap}
	}
	for _, tc := range []struct {
		name string
		step formatv0.WalkthroughStep
		want []string
	}{
		{"a trap on a wrong option", fork(formatv0.ForkOption{Text: "a", Right: &yes}, formatv0.ForkOption{Text: "b", Trap: &yes}), nil},
		{"a trap on a right option", fork(formatv0.ForkOption{Text: "a", Right: &yes, Trap: &yes}, formatv0.ForkOption{Text: "b", Trap: &yes}),
			[]string{"#/steps/0/fork/options/0/trap"}},
		{"a right option with trap false", fork(formatv0.ForkOption{Text: "a", Right: &yes, Trap: &no}), nil},
		{"an option right false with a trap", fork(formatv0.ForkOption{Text: "a", Right: &yes}, formatv0.ForkOption{Text: "b", Right: &no, Trap: &yes}), nil},
		{"a trap on a wrong state", state(`{"chosen":["B"]}`, wrong(`{"chosen":["A"]}`, &yes)), nil},
		{"a trap on the state expected, its keys in another order", state(`{"chosen":["B"],"seen":true}`,
			wrong(`{"chosen":["A"],"seen":true}`, &yes), wrong(`{"seen":true,"chosen":["B"]}`, &yes)), []string{"#/steps/0/state/wrong/1/trap"}},
		{"a trap on the state expected, -0 for 0", state(`{"at":0}`, wrong(`{"at":-0}`, &yes)), []string{"#/steps/0/state/wrong/0/trap"}},
		{"a trap on the state expected, a list in another order", state(`{"chosen":["A","B"]}`, wrong(`{"chosen":["B","A"]}`, &yes)), nil},
		{"the state expected that is no trap", state(`{"chosen":["B"]}`, wrong(`{"chosen":["B"]}`, nil), wrong(`{"chosen":["B"]}`, &no)), nil},
		{"a step of neither", formatv0.WalkthroughStep{Stage: "key"}, nil},
	} {
		if got := breaches(tc.step); !slices.Equal(got, tc.want) {
			t.Errorf("%s: breaches at %v, want %v", tc.name, got, tc.want)
		}
	}
	if sameJSON(json.RawMessage(`{`), json.RawMessage(`{`)) {
		t.Error("a text that is no JSON is the same value as another")
	}
}
