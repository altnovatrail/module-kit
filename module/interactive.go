package module

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/altnovatrail/spec/types/formatv0"
)

// The IDs of the rules of an interactive segment of a lesson: what its file alone shows. What only
// the widget kind knows — its parts, its moves, its states and the proofs of its scenes — is
// modules' gate's, which runs the kind's solver; module-kit has none.
const (
	RuleLessonSceneNames = "lesson.scene-names"
	RuleLessonStepPlaces = "lesson.step-places"
	RuleLessonForkRight  = "lesson.fork-right"
)

// interactive checks the rules of each interactive segment of a lesson: every step's view names a
// scene of the segment, and some step's view names each scene (lesson.scene-names); no two pieces of
// a step's statement are the same word, no place stands twice among the marks a step expects, a
// word takes mark and no other mark and mark stands only on a word, as the reading of strokes gives
// a word no other mark and gives mark to nothing else, a step of no tap expects marks on words
// alone, as no stroke on a part is read, a step of tap names no word among the parts that take a
// tap and expects the tap's marks alone on a part,
// where the step ignores marks on other places the words for a wrong mark name only a place it
// expects one on, and a step that does not ignore them expects every mark an earlier step of its
// stage expects or lays, as those marks stay for the stage (lesson.step-places); and a fork has an
// option that is right (lesson.fork-right).
func (c *checker) interactive(path string, lesson formatv0.Lesson) {
	for i, segment := range lesson.Segments {
		if segment.Interactive == nil {
			continue
		}
		where := []string{"segments", strconv.Itoa(i), "interactive"}
		viewed := map[formatv0.WidgetName]bool{}
		stays := map[formatv0.WalkthroughStepStage]map[formatv0.PlaceID]string{}
		for n, step := range segment.Interactive.Walkthrough.Steps {
			place := slices.Concat(where, []string{"walkthrough", "steps", strconv.Itoa(n)})
			viewed[step.View.Scene] = true
			if !hasKey(segment.Interactive.Scenes, step.View.Scene) {
				c.add(RuleLessonSceneNames, path, 0, 0, at(slices.Concat(place, []string{"view", "scene"})...),
					fmt.Sprintf("the step views the scene %s, which the segment does not have", step.View.Scene))
			}
			c.stepPlaces(path, step, place, stays[step.Stage])
			c.stays(path, step, place, stays)
			if step.Fork != nil && !slices.ContainsFunc(step.Fork.Options, func(o formatv0.ForkOption) bool { return o.Right != nil && *o.Right }) {
				c.add(RuleLessonForkRight, path, 0, 0, at(slices.Concat(place, []string{"fork", "options"})...),
					"no option of the fork is right: a learner could pick none that goes on")
			}
		}
		for _, name := range slices.Sorted(maps.Keys(segment.Interactive.Scenes)) {
			if !viewed[name] {
				c.add(RuleLessonSceneNames, path, 0, 0, at(slices.Concat(where, []string{"scenes", string(name)})...),
					fmt.Sprintf("the scene %s is the scene of no step's view", name))
			}
		}
	}
}

// stays checks lesson.step-places on the marks that stay for a stage: a step that does not ignore
// others expects every mark an earlier step of its stage expects or lays, on the same place, as such
// a mark would read as wrong there. It adds the step's own to them.
func (c *checker) stays(path string, step formatv0.WalkthroughStep, place []string, stays map[formatv0.WalkthroughStepStage]map[formatv0.PlaceID]string) {
	if step.Marks == nil {
		return
	}
	earlier := stays[step.Stage]
	if earlier == nil {
		earlier = map[formatv0.PlaceID]string{}
		stays[step.Stage] = earlier
	}
	if step.Marks.Others == nil || *step.Marks.Others != formatv0.ExpectedMarksOthersIgnored {
		own := map[formatv0.PlaceID]string{}
		for _, mark := range step.Marks.Places {
			own[mark.Place] = string(mark.Mark)
		}
		for _, key := range slices.Sorted(maps.Keys(earlier)) {
			if own[key] != earlier[key] {
				c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "places"})...),
					fmt.Sprintf("an earlier step of the stage %s expects or lays %s on %s, which stays for the stage, and the step neither expects it nor ignores others", step.Stage, earlier[key], key))
				break
			}
		}
	}
	for _, mark := range step.Marks.Places {
		earlier[mark.Place] = string(mark.Mark)
	}
	for _, lay := range step.Marks.Lays {
		earlier[lay.Place] = lay.Mark
	}
}

// stepPlaces checks lesson.step-places on one step of a walkthrough, at place; earlier holds the
// marks that earlier steps of its stage expect or lay, by place, which stay for it.
func (c *checker) stepPlaces(path string, step formatv0.WalkthroughStep, place []string, earlier map[formatv0.PlaceID]string) {
	words := map[formatv0.PlaceID]bool{}
	for k, part := range step.Statement {
		if part.Word == nil {
			continue
		}
		if words[*part.Word] {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"statement", strconv.Itoa(k), "word"})...),
				fmt.Sprintf("the word ID %s stands at an earlier piece of the statement too: each word has its own", *part.Word))
		}
		words[*part.Word] = true
	}
	marks := step.Marks
	if marks == nil {
		return
	}
	for k, id := range marks.TapOn {
		if words[id] {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "tap_on", strconv.Itoa(k)})...),
				fmt.Sprintf("%s is a word of the statement, and a word takes no tap: the pen marks it", id))
		}
	}
	expected := map[formatv0.PlaceID]bool{}
	for k, mark := range marks.Places {
		where := slices.Concat(place, []string{"marks", "places", strconv.Itoa(k)})
		if expected[mark.Place] {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(where...),
				fmt.Sprintf("the place %s stands among the expected marks twice, and a place has one mark expected", mark.Place))
		}
		expected[mark.Place] = true
		stayed, ok := earlier[mark.Place]
		c.placeMark(path, marks.Tap, words, mark.Place, string(mark.Mark), ok && stayed == string(mark.Mark), where, "the step expects")
	}
	for k, wrong := range marks.Wrong {
		mark := ""
		if wrong.Mark != nil && *wrong.Mark != formatv0.WrongMarkMarkNone {
			mark = string(*wrong.Mark)
		}
		_, stayed := earlier[wrong.Place]
		c.placeMark(path, marks.Tap, words, wrong.Place, mark, stayed, slices.Concat(place, []string{"marks", "wrong", strconv.Itoa(k)}), "the words are for")
	}
	laid := map[formatv0.PlaceID]bool{}
	for k, lay := range marks.Lays {
		switch {
		case marks.Tap == nil || *marks.Tap == formatv0.ExpectedMarksTapLoop:
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "lays", strconv.Itoa(k)})...),
				"the program lays marks only on a step of tap of cross_out or tick: a ring it laid and a ring tapped would be one mark")
		case words[lay.Place] || expected[lay.Place] || laid[lay.Place]:
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "lays", strconv.Itoa(k), "place"})...),
				fmt.Sprintf("%s is a word, a place the step expects a mark on, or laid twice", lay.Place))
		}
		laid[lay.Place] = true
	}
	if marks.Others == nil || *marks.Others != formatv0.ExpectedMarksOthersIgnored {
		return
	}
	for k, wrong := range marks.Wrong {
		if !expected[wrong.Place] {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "wrong", strconv.Itoa(k), "place"})...),
				fmt.Sprintf("the words are for a wrong mark on %s, a place the step expects no mark on, and it ignores marks on other places", wrong.Place))
		}
	}
}

// placeMark checks lesson.step-places on one mark on a place, in places or in wrong, at where; mark
// is empty where wrong names none or any mark, and stayed tells that the place's mark stays from an
// earlier step of the stage — in places, that very mark. A word takes mark alone and mark stands
// on a word alone, as the reading of strokes gives a word nothing else and nothing else mark. On a
// step of no tap a part stands only where its mark stayed, as no stroke on a part is read and those
// marks are still there; on a step of tap it takes the tap's marks alone — a cross, a ring, or ✓
// and the ✗ a second tap turns it to —, as a tap puts nothing else on it.
func (c *checker) placeMark(path string, tap *formatv0.ExpectedMarksTap, words map[formatv0.PlaceID]bool, id formatv0.PlaceID, mark string, stayed bool, where []string, says string) {
	switch {
	case words[id]:
		if mark != "" && mark != string(formatv0.MarkMark) {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(append(where, "mark")...),
				fmt.Sprintf("%s %s on the word %s, but a word takes mark and no other mark", says, mark, id))
		}
	case mark == string(formatv0.MarkMark):
		c.add(RuleLessonStepPlaces, path, 0, 0, at(append(where, "mark")...),
			fmt.Sprintf("%s mark on the part %s, but mark stands only on a word", says, id))
	case tap == nil:
		if !stayed {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(append(where, "place")...),
				fmt.Sprintf("%q is a part of the widget whose mark stays from no earlier step of the stage, and a step of no tap reads no mark on a part: it expects marks on words alone", id))
		}
	case mark != "" && mark != string(*tap) && (*tap != formatv0.ExpectedMarksTapTick || mark != string(formatv0.MarkCross)):
		c.add(RuleLessonStepPlaces, path, 0, 0, at(append(where, "mark")...),
			fmt.Sprintf("%s %s on the part %s, but on a step of tap %s a part takes that mark alone", says, mark, id, *tap))
	}
}
