package module

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/normal"
	"github.com/altnovatrail/module-kit/leak"
	"github.com/altnovatrail/module-kit/verdict"
)

// The IDs of the rules of the leak check on the texts of a module.
const (
	RuleTaskNoLeaks   = "task.no-leaks"
	RuleLessonNoLeaks = "lesson.no-leaks"
)

// A text of a module that a rule of the leak check searches: the text, the place of the breach that
// it gives in the file of its task or its lesson, and, for a text of another part, where the text
// stands, its file and its place in it, such as techniques.yaml#/techniques/count-gaps/title.
type searchedText struct {
	text, place, at string
	// phrasesOnly is set for a text piece of a line of a worked example on a workbook, which is
	// searched for leak phrases but for no key: the keys of its lesson's pages are numbers that
	// the example's lines write by their nature.
	phrasesOnly bool
	// own are the magnitudes of the whole numbers of the key of a step of a walkthrough, or of a
	// scene, whose texts these are: a number among them in its texts is no task's key.
	own []*big.Rat
}

func (t searchedText) said() string {
	if t.at == "" {
		return "the text"
	}
	return "the text at " + t.at
}

// searchOf gives the leak check of the task at path, a task that is no template, built once for
// every rule that searches for its keys and leak phrases. The check of a module reads a template
// through its instances, each on a checker of its own, so a template here is a fault of module-kit.
func (c *checker) searchOf(path string, task formatv0.Task) *leak.Search {
	if s, ok := c.searches[path]; ok {
		return s
	}
	s, err := leak.For(task)
	if err != nil {
		panic(fmt.Sprintf("module: the leak check of a task that is no template: %v", err))
	}
	if c.searches == nil {
		c.searches = map[string]*leak.Search{}
	}
	c.searches[path] = s
	return s
}

// ownShown gives the texts of a task itself that task.no-leaks searches, which the learner can see
// before the task is solved: its givens, unknown and leading question, the text of each of its trap
// values and the simpler case of each of its items; and, of an instance of a template, the picture
// path of each part of its statement and its solution, whose names the numbers of the instance fill.
// The picture path of a task that is no template is its author's name, and not searched.
// They are in its file, so the rule searches them within the part.
func ownShown(task formatv0.Task, instance bool) []searchedText {
	var texts []searchedText
	if task.LeadingQuestion != nil {
		texts = append(texts, searchedText{text: string(*task.LeadingQuestion), place: at("leading_question")})
	}
	if instance {
		for _, list := range []struct {
			parts []formatv0.StatementPart
			name  string
		}{{task.Statement, "statement"}, {task.Solution, "solution"}} {
			for k, part := range list.parts {
				if part.Picture != nil {
					texts = append(texts, searchedText{text: string(*part.Picture), place: at(list.name, strconv.Itoa(k), "picture")})
				}
			}
		}
	}
	for k, given := range task.Givens {
		texts = append(texts, searchedText{text: string(given), place: at("givens", strconv.Itoa(k))})
	}
	if task.Unknown != nil {
		texts = append(texts, searchedText{text: string(*task.Unknown), place: at("unknown")})
	}
	for i, item := range task.Items {
		slots, places := slotsOf(item, i)
		for n, slot := range slots {
			for k, trapValue := range slot.Check.TrapValues {
				if trapValue.Text != nil {
					tokens := slices.Concat(places[n], []string{"check", "trap_values", strconv.Itoa(k), "text"})
					texts = append(texts, searchedText{text: string(*trapValue.Text), place: at(tokens...)})
				}
			}
		}
		if item.SimplerCase != nil {
			texts = append(texts, searchedText{text: string(*item.SimplerCase), place: at("items", strconv.Itoa(i), "simpler_case")})
		}
	}
	return texts
}

// partsShown gives the texts of the module's other parts that task.no-leaks searches for a task: the
// title, description and example of each technique it names and the alt of its picture, the title,
// description and signals of its class, the title and description of each solving step,
// which every task goes through, the trap_advice of each trap it names — in its traps and in the trap
// values of its checks —, the manifest's tagline and description, which the page of the module
// shows, the texts of the memo, and, when it has an item with a verdict, the manifest's rung
// templates. A breach stands where the task names the technique, the class or the trap, the first
// place for a trap named twice, and at the task as a whole for a solving step, a text of the
// manifest and one of the memo. A technique, a class or a trap that the module's catalog does not
// have breaks task.known-techniques, task.known-class or task.known-traps instead.
func partsShown(task formatv0.Task, p parts) []searchedText {
	var texts []searchedText
	if p.techniques != nil {
		for k, id := range task.Techniques {
			technique, ok := p.techniques.Techniques[id]
			if !ok {
				continue
			}
			texts = append(texts, techniqueShown(technique, id, at("techniques", strconv.Itoa(k)))...)
		}
	}
	if task.Class != nil && p.classes != nil {
		if class, ok := p.classes.Classes[*task.Class]; ok {
			texts = append(texts, classShown(class, *task.Class, at("class"))...)
		}
	}
	if p.traps != nil {
		named := map[formatv0.TrapID]bool{}
		for _, t := range namedTraps(task) {
			trap, ok := p.traps.Traps[t.id]
			if !ok || named[t.id] {
				continue
			}
			named[t.id] = true
			texts = append(texts, searchedText{text: string(trap.TrapAdvice), place: t.place, at: trapsPath + at("traps", string(t.id), "trap_advice")})
		}
	}
	if p.steps != nil {
		for k, step := range p.steps.Steps {
			texts = append(texts, searchedText{text: string(step.Title), place: at(), at: stepsPath + at("steps", strconv.Itoa(k), "title")})
			if step.Description != nil {
				texts = append(texts, searchedText{text: string(*step.Description), place: at(), at: stepsPath + at("steps", strconv.Itoa(k), "description")})
			}
		}
	}
	if p.manifest.Tagline != nil {
		texts = append(texts, searchedText{text: string(*p.manifest.Tagline), place: at(), at: manifestPath + at("tagline")})
	}
	for k, paragraph := range p.manifest.Description {
		texts = append(texts, searchedText{text: string(paragraph), place: at(), at: manifestPath + at("description", strconv.Itoa(k))})
	}
	if p.memo != nil {
		for _, t := range explanationShown(p.memo.Parts, "parts") {
			texts = append(texts, searchedText{text: t.text, place: at(), at: memoPath + t.place})
		}
	}
	if hasVerdict(task) {
		for k, template := range p.manifest.RungTemplates {
			texts = append(texts, searchedText{text: string(template), place: at(), at: manifestPath + at("rung_templates", strconv.Itoa(k))})
		}
	}
	return texts
}

// techniqueShown gives the texts of a technique of the catalog that the learner's app shows on its
// card — its title, description and example, and the alt of its picture —, each at place, the
// place where the task or the lesson names it.
func techniqueShown(technique formatv0.Technique, id formatv0.TechniqueID, place string) []searchedText {
	where := func(tokens ...string) string {
		return techniquesPath + at(slices.Concat([]string{"techniques", string(id)}, tokens)...)
	}
	texts := []searchedText{{text: string(technique.Title), place: place, at: where("title")}}
	if technique.Description != nil {
		texts = append(texts, searchedText{text: string(*technique.Description), place: place, at: where("description")})
	}
	if technique.Example != nil {
		texts = append(texts, searchedText{text: string(*technique.Example), place: place, at: where("example")})
	}
	if technique.Picture != nil {
		texts = append(texts, searchedText{text: technique.Picture.Alt, place: place, at: where("picture", "alt")})
	}
	return texts
}

// classShown gives the texts of a class of the catalog that the learner's app may show — its title,
// description and signals —, each at place, the place where the task or the lesson names it.
func classShown(class formatv0.Class, id formatv0.ClassID, place string) []searchedText {
	where := func(tokens ...string) string {
		return classesPath + at(slices.Concat([]string{"classes", string(id)}, tokens)...)
	}
	texts := []searchedText{{text: string(class.Title), place: place, at: where("title")}}
	if class.Description != nil {
		texts = append(texts, searchedText{text: string(*class.Description), place: place, at: where("description")})
	}
	for k, signal := range class.Signals {
		texts = append(texts, searchedText{text: string(signal), place: place, at: where("signals", strconv.Itoa(k))})
	}
	return texts
}

// explanationShown gives the texts of parts as an explanation has them — the paragraphs, the alt of
// the pictures and the texts of the numbered lists —, each at its place under the member tokens.
func explanationShown(parts []formatv0.ExplanationPart, tokens ...string) []searchedText {
	var texts []searchedText
	for k, part := range parts {
		partAt := slices.Concat(tokens, []string{strconv.Itoa(k)})
		if part.Text != nil {
			texts = append(texts, searchedText{text: string(*part.Text), place: at(slices.Concat(partAt, []string{"text"})...)})
		}
		if part.Alt != nil {
			texts = append(texts, searchedText{text: *part.Alt, place: at(slices.Concat(partAt, []string{"alt"})...)})
		}
		for j, text := range part.NumberedList {
			texts = append(texts, searchedText{text: string(text), place: at(slices.Concat(partAt, []string{"numbered_list", strconv.Itoa(j)})...)})
		}
	}
	return texts
}

type trapAt struct {
	id    formatv0.TrapID
	place string
}

// namedTraps gives the traps that a task names, in its traps and then in the trap values of its
// checks, each with its place.
func namedTraps(task formatv0.Task) []trapAt {
	var found []trapAt
	for k, id := range task.Traps {
		found = append(found, trapAt{id, at("traps", strconv.Itoa(k))})
	}
	for i, item := range task.Items {
		slots, places := slotsOf(item, i)
		for n, slot := range slots {
			for k, trapValue := range slot.Check.TrapValues {
				found = append(found, trapAt{trapValue.Trap, at(slices.Concat(places[n], []string{"check", "trap_values", strconv.Itoa(k), "trap"})...)})
			}
		}
	}
	return found
}

// taskLeaks checks task.no-leaks on texts of a module: none of them holds a key or a leak phrase of
// the task, as the leak check finds them. A breach for each text that holds one, naming each it
// holds. It reads a task that is no template: a template is searched through its instances, each a
// task of its own.
func (c *checker) taskLeaks(path string, task formatv0.Task, texts []searchedText) {
	if len(texts) == 0 {
		return
	}
	search := c.searchOf(path, task)
	for _, t := range texts {
		if found := search.In(t.text); len(found) > 0 {
			c.add(RuleTaskNoLeaks, path, 0, 0, t.place,
				fmt.Sprintf("%s holds %s, and the learner can see it before the task is solved", t.said(), leaksSaid(task, "", found)))
		}
	}
}

// lessonShown gives the texts of a lesson that lesson.no-leaks searches, each at its place: its
// title, the paragraphs, the alt of the pictures and the texts of the numbered lists of each
// explanation, the paragraphs and the alt of the pictures of each worked example's statement and
// demo, and, for leak phrases alone, the text pieces of the lines of a worked example on a workbook;
// the texts of its adult's card; of the catalogs, the texts of its class and of its technique; and
// the texts of each step of an interactive segment and every string of its scenes, each with the
// numbers of its own key.
func lessonShown(lesson formatv0.Lesson, p parts) []searchedText {
	texts := []searchedText{{text: string(lesson.Title), place: at("title")}}
	texts = append(texts, adultShown(lesson.ForAdult)...)
	if lesson.Class != nil && p.classes != nil {
		if class, ok := p.classes.Classes[*lesson.Class]; ok {
			texts = append(texts, classShown(class, *lesson.Class, at("class"))...)
		}
	}
	if lesson.Technique != nil && p.techniques != nil {
		if technique, ok := p.techniques.Techniques[*lesson.Technique]; ok {
			texts = append(texts, techniqueShown(technique, *lesson.Technique, at("technique"))...)
		}
	}
	add := func(text *formatv0.Text, alt *string, tokens ...string) {
		if text != nil {
			texts = append(texts, searchedText{text: string(*text), place: at(slices.Concat(tokens, []string{"text"})...)})
		}
		if alt != nil {
			texts = append(texts, searchedText{text: *alt, place: at(slices.Concat(tokens, []string{"alt"})...)})
		}
	}
	for i, segment := range lesson.Segments {
		segmentAt := []string{"segments", strconv.Itoa(i)}
		texts = append(texts, explanationShown(segment.Explanation, slices.Concat(segmentAt, []string{"explanation"})...)...)
		if segment.Interactive != nil {
			texts = append(texts, interactiveShown(*segment.Interactive, slices.Concat(segmentAt, []string{"interactive"}))...)
		}
		if example := segment.WorkedExample; example != nil {
			for k, part := range example.Statement {
				add(part.Text, part.Alt, slices.Concat(segmentAt, []string{"worked_example", "statement", strconv.Itoa(k)})...)
			}
			for k, part := range example.Demo {
				add(part.Text, part.Alt, slices.Concat(segmentAt, []string{"worked_example", "demo", strconv.Itoa(k)})...)
			}
			for l, line := range example.Lines {
				for k, part := range line.Line {
					if part.Text != nil {
						texts = append(texts, searchedText{text: string(*part.Text), phrasesOnly: true,
							place: at(slices.Concat(segmentAt, []string{"worked_example", "lines", strconv.Itoa(l), "line", strconv.Itoa(k), "text"})...)})
					}
				}
			}
		}
	}
	return texts
}

// adultShown gives the texts of a lesson's adult's card, each at its place: every text of each part
// and the alt of its drawing.
func adultShown(card *formatv0.ForAdult) []searchedText {
	if card == nil {
		return nil
	}
	text := func(t string, tokens ...string) searchedText {
		return searchedText{text: t, place: at(slices.Concat([]string{"for_adult"}, tokens)...)}
	}
	texts := []searchedText{text(string(card.Idea), "idea"), text(string(card.Drawing.Text), "drawing", "text")}
	if card.Drawing.Picture != nil {
		texts = append(texts, text(card.Drawing.Picture.Alt, "drawing", "picture", "alt"))
	}
	for k, ask := range card.Ask {
		texts = append(texts, text(string(ask), "ask", strconv.Itoa(k)))
	}
	for k, m := range card.Mistakes {
		texts = append(texts, text(string(m.Mistake), "mistakes", strconv.Itoa(k), "mistake"), text(string(m.Say), "mistakes", strconv.Itoa(k), "say"))
	}
	for k, avoid := range card.Avoid {
		texts = append(texts, text(string(avoid), "avoid", strconv.Itoa(k)))
	}
	return append(texts, text(string(card.Game), "game"), text(string(card.Praise), "praise"))
}

// interactiveShown gives the texts of an interactive segment at the place tokens, each with the
// numbers of its own key: of each step of its walkthrough — its statement, its pieces joined as the
// learner reads them, its instruction, the buddy's lines, its leading question and praise, the
// words for each wrong mark or state and otherwise, and the text and words of each option of its
// fork —, with those of its scene's key and its own goal's; and every string of each scene, which
// the widget may draw, with those of the scene's key.
func interactiveShown(segment formatv0.Interactive, tokens []string) []searchedText {
	var texts []searchedText
	for n, step := range segment.Walkthrough.Steps {
		var keys []*json.RawMessage
		if scene, ok := segment.Scenes[step.View.Scene]; ok {
			keys = append(keys, scene.Key)
		}
		if step.State != nil {
			keys = append(keys, step.State.Key)
		}
		own := keyNumbers(keys...)
		stepAt := slices.Concat(tokens, []string{"walkthrough", "steps", strconv.Itoa(n)})
		text := func(t string, more ...string) {
			texts = append(texts, searchedText{text: t, place: at(slices.Concat(stepAt, more)...), own: own})
		}
		if len(step.Statement) > 0 {
			var joined strings.Builder
			for _, part := range step.Statement {
				joined.WriteString(string(part.Text))
			}
			text(joined.String(), "statement")
		}
		if step.Instruction != nil {
			text(string(*step.Instruction), "instruction")
		}
		for k, line := range step.Lines {
			text(string(line), "lines", strconv.Itoa(k))
		}
		if step.LeadingQuestion != nil {
			text(string(*step.LeadingQuestion), "leading_question")
		}
		if step.Praise != nil {
			text(string(*step.Praise), "praise")
		}
		if m := step.Marks; m != nil {
			for k, wrong := range m.Wrong {
				text(string(wrong.Text), "marks", "wrong", strconv.Itoa(k), "text")
			}
			text(string(m.Otherwise), "marks", "otherwise")
		}
		if s := step.State; s != nil {
			for k, wrong := range s.Wrong {
				text(string(wrong.Text), "state", "wrong", strconv.Itoa(k), "text")
			}
			text(string(s.Otherwise), "state", "otherwise")
		}
		if step.Fork != nil {
			for k, option := range step.Fork.Options {
				text(string(option.Text), "fork", "options", strconv.Itoa(k), "text")
				if option.Feedback != nil {
					text(string(*option.Feedback), "fork", "options", strconv.Itoa(k), "feedback")
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(segment.Scenes)) {
		scene := segment.Scenes[name]
		own := keyNumbers(scene.Key)
		for _, s := range leak.Strings(scene.Scene) {
			texts = append(texts, searchedText{text: s, place: at(slices.Concat(tokens, []string{"scenes", string(name), "scene"})...), own: own})
		}
	}
	return texts
}

// keyNumbers gives the magnitudes of the whole numbers of keys in the form of a kind solver's proof:
// the key itself, or those of its list. A key that is absent, or holds no whole number, gives none.
func keyNumbers(keys ...*json.RawMessage) []*big.Rat {
	var numbers []*big.Rat
	for _, key := range keys {
		if key == nil {
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(*key))
		decoder.UseNumber()
		var value any
		if decoder.Decode(&value) != nil {
			continue
		}
		values, ok := value.([]any)
		if !ok {
			values = []any{value}
		}
		for _, v := range values {
			number, ok := v.(json.Number)
			if !ok {
				continue
			}
			if r, ok := new(big.Rat).SetString(string(number)); ok && r.IsInt() {
				numbers = append(numbers, r.Abs(r))
			}
		}
	}
	return numbers
}

// lessonLeaks checks lesson.no-leaks: no text of a lesson holds a key or a leak phrase of a task of
// the module that it names, as the leak check finds them, after the task's segment too, since the
// open view of a lesson reaches the learner's app whole. A breach for each text and each task whose
// keys or leak phrases it holds. A task that the module does not have breaks lesson.known-tasks
// instead, and a template is searched through its instances, for the keys and leak phrases of each.
func (c *checker) lessonLeaks(path string, lesson formatv0.Lesson, p parts) {
	named := lessonTasks(lesson, p.tasks)
	texts := lessonShown(lesson, p)
	for _, i := range slices.Sorted(maps.Keys(named)) {
		file := taskPath(string(*lesson.Segments[i].Task))
		e, ok := p.templates[file]
		if !ok {
			c.lessonTaskLeaks(path, i, file, named[i], texts)
			c.exampleSolves(path, lesson, i, file, named[i])
			continue
		}
		c.onInstances(e, func(sub *checker, inst instance) {
			if len(inst.invalid) == 0 {
				sub.lessonTaskLeaks(path, i, file, inst.task, texts)
				sub.exampleSolves(path, lesson, i, file, inst.task)
			}
		})
	}
}

// lessonTaskLeaks checks lesson.no-leaks on the texts of a lesson for one task that it names, at the
// segment segment, a task of the file file that is no template: an instance, for a template.
func (c *checker) lessonTaskLeaks(path string, segment int, file string, task formatv0.Task, texts []searchedText) {
	search := c.searchOf(file, task)
	for _, t := range texts {
		found := search.InExcept(t.text, t.own)
		if t.phrasesOnly {
			found = slices.DeleteFunc(found, func(l leak.Leak) bool { return l.Kind != leak.Phrase })
		}
		if len(found) > 0 {
			c.add(RuleLessonNoLeaks, path, 0, 0, t.place,
				fmt.Sprintf("the text holds %s, of the task that #/segments/%d/task names, and the learner sees the whole lesson before the task is solved", leaksSaid(task, file, found), segment))
		}
	}
}

// leaksSaid writes what the leak check found, each a key by the place of its answer slot or a leak
// phrase by its place, in the task's file, which file names when the breach is in another.
func leaksSaid(task formatv0.Task, file string, found []leak.Leak) string {
	said := make([]string, len(found))
	for n, l := range found {
		switch l.Kind {
		case leak.Key:
			_, places := slotsOf(task.Items[l.Item], l.Item)
			said[n] = fmt.Sprintf("the key %q of the answer slot at %s%s", l.Written, file, at(places[l.Slot]...))
		case leak.Phrase:
			said[n] = fmt.Sprintf("the leak phrase %q at %s%s", l.Written, file, at("leak_phrases", strconv.Itoa(l.Phrase)))
		}
	}
	if len(said) == 1 {
		return said[0]
	}
	return strings.Join(said[:len(said)-1], ", ") + " and " + said[len(said)-1]
}

// exampleSolves checks the part of lesson.no-leaks that reads the lines of a worked example on a
// workbook, for one task that the lesson names, at the segment segment, a task of the file file that
// is no template: an instance, for a template. A line of the example solves a line of the task when
// it has the same pieces in the same order, its texts are those of the task's line in their normal
// form, and the value of each box is equal, as its box's check compares it, to that box's key.
// A box whose check has no key, a predicate's, is solved by no value.
func (c *checker) exampleSolves(path string, lesson formatv0.Lesson, segment int, file string, task formatv0.Task) {
	for i, s := range lesson.Segments {
		example := s.WorkedExample
		if example == nil {
			continue
		}
		for l, line := range example.Lines {
			for n, item := range task.Items {
				if solves(line, item) {
					c.add(RuleLessonNoLeaks, path, 0, 0, at("segments", strconv.Itoa(i), "worked_example", "lines", strconv.Itoa(l)),
						fmt.Sprintf("the line solves item %d of the task that #/segments/%d/task names, %s: it has the item's pieces, and each box the item's key, and the learner sees the whole lesson before the task is solved", n+1, segment, file))
				}
			}
		}
	}
}

// solves says whether a line of a worked example solves the line of an item of a task, as
// exampleSolves reads it.
func solves(line formatv0.ExampleLine, item formatv0.Item) bool {
	if len(line.Line) == 0 || len(line.Line) != len(item.Line) {
		return false
	}
	slots := verdict.AnswerSlots(item)
	box := 0
	for k, piece := range line.Line {
		part := item.Line[k]
		switch {
		case piece.Text != nil && part.Text != nil:
			if normal.Search(string(*piece.Text)) != normal.Search(string(*part.Text)) {
				return false
			}
		case piece.Binding != nil && part.Binding != nil:
			slot := slots[box]
			box++
			if piece.Value == nil || slot.Check.Key == nil || !verdict.Same(slot, string(*piece.Value), *slot.Check.Key) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
