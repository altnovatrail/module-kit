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
// a step's statement are the same word, no place stands twice among the marks a step expects, alone
// or in a group, a word takes mark and no other mark and mark stands only on a word, as the reading
// of marks gives a word no other mark and gives mark to nothing else, and, where the step ignores
// marks on other places, the words for a wrong mark name only a place it expects one on
// (lesson.step-places); and a fork has an option that is right
// (lesson.fork-right).
func (c *checker) interactive(path string, lesson formatv0.Lesson) {
	for i, segment := range lesson.Segments {
		if segment.Interactive == nil {
			continue
		}
		where := []string{"segments", strconv.Itoa(i), "interactive"}
		viewed := map[formatv0.WidgetName]bool{}
		for n, step := range segment.Interactive.Walkthrough.Steps {
			place := slices.Concat(where, []string{"walkthrough", "steps", strconv.Itoa(n)})
			viewed[step.View.Scene] = true
			if !hasKey(segment.Interactive.Scenes, step.View.Scene) {
				c.add(RuleLessonSceneNames, path, 0, 0, at(slices.Concat(place, []string{"view", "scene"})...),
					fmt.Sprintf("the step views the scene %s, which the segment does not have", step.View.Scene))
			}
			c.stepPlaces(path, step, place)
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

// stepPlaces checks lesson.step-places on one step of a walkthrough, at place.
func (c *checker) stepPlaces(path string, step formatv0.WalkthroughStep, place []string) {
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
	if step.Marks == nil {
		return
	}
	expected := map[formatv0.PlaceID]bool{}
	for k, mark := range step.Marks.Places {
		named := mark.Group
		if mark.Place != nil {
			named = []formatv0.PlaceID{*mark.Place}
		}
		for _, id := range named {
			if expected[id] {
				c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "places", strconv.Itoa(k)})...),
					fmt.Sprintf("the place %s stands among the expected marks twice, and a place has one mark expected", id))
			}
			expected[id] = true
		}
		if mark.Place == nil && slices.ContainsFunc(mark.Group, func(id formatv0.PlaceID) bool { return words[id] }) ||
			mark.Place != nil && words[*mark.Place] != (mark.Mark == formatv0.MarkMark) {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "places", strconv.Itoa(k), "mark"})...),
				fmt.Sprintf("the step expects %s, but a word takes mark and no other mark, and mark stands only on a word", mark.Mark))
		}
	}
	for k, wrong := range step.Marks.Wrong {
		if wrong.Mark == nil || *wrong.Mark == formatv0.WrongMarkMarkNone {
			continue
		}
		if words[wrong.Place] != (*wrong.Mark == formatv0.WrongMarkMarkMark) {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "wrong", strconv.Itoa(k), "mark"})...),
				fmt.Sprintf("the words are for %s on %s, but a word takes mark and no other mark, and mark stands only on a word", *wrong.Mark, wrong.Place))
		}
	}
	c.tapPlaces(path, step.Marks, words, expected, place)
	if step.Marks.Others == nil || *step.Marks.Others != formatv0.ExpectedMarksOthersIgnored {
		return
	}
	for k, wrong := range step.Marks.Wrong {
		if !expected[wrong.Place] {
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "wrong", strconv.Itoa(k), "place"})...),
				fmt.Sprintf("the words are for a wrong mark on %s, a place the step expects no mark on, and it ignores marks on other places", wrong.Place))
		}
	}
}

// tapPlaces checks lesson.step-places on the marks of a step of tap: a part takes the tap's mark
// alone, in places and in wrong, as nothing else can come on it; and the marks the program lays
// stand only on such a step, each on a part that places does not name, once.
func (c *checker) tapPlaces(path string, marks *formatv0.ExpectedMarks, words, expected map[formatv0.PlaceID]bool, place []string) {
	if marks.Tap != nil {
		tap := string(*marks.Tap)
		for k, mark := range marks.Places {
			if mark.Place == nil || !words[*mark.Place] && string(mark.Mark) != tap {
				c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "places", strconv.Itoa(k), "mark"})...),
					fmt.Sprintf("the step expects %s on a part, but on a step of tap %s a part takes that mark alone", mark.Mark, tap))
			}
		}
		for k, wrong := range marks.Wrong {
			if wrong.Mark != nil && !words[wrong.Place] && *wrong.Mark != formatv0.WrongMarkMarkNone && string(*wrong.Mark) != tap {
				c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "wrong", strconv.Itoa(k), "mark"})...),
					fmt.Sprintf("the words are for %s on %s, but on a step of tap %s a part takes that mark alone", *wrong.Mark, wrong.Place, tap))
			}
		}
	}
	laid := map[formatv0.PlaceID]bool{}
	for k, lay := range marks.Lays {
		switch {
		case marks.Tap == nil:
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "lays", strconv.Itoa(k)})...),
				"the program lays marks only on a step of tap")
		case words[lay.Place] || expected[lay.Place] || laid[lay.Place]:
			c.add(RuleLessonStepPlaces, path, 0, 0, at(slices.Concat(place, []string{"marks", "lays", strconv.Itoa(k), "place"})...),
				fmt.Sprintf("%s is a word, a place the step expects a mark on, or laid twice", lay.Place))
		}
		laid[lay.Place] = true
	}
}
