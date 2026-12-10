package module

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/canonical"
	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/verdict"
)

// The IDs of the rules of the widgets that a module's lessons and tasks stand on, of the option keys
// of a task on a widget, and of the scene vectors of a task answered by its widget's state.
const (
	RuleWidgets            = "module.widgets"
	RuleWidgetNumbers      = "module.widget-numbers"
	RuleTaskOptionKeys     = "task.option-keys"
	RuleTaskSceneVectors   = "task.scene-vectors"
	RuleTaskStatePredicate = "task.state-predicate"
)

// The ends of the names of a widget kind's three files in widgets/, after the kind's name: its
// bundle, its bundle's file and its handles file.
const (
	bundleEnd     = ".html"
	bundleFileEnd = ".bundle.json"
	handlesEnd    = ".handles.json"
)

// widgetFileEnds are the ends, longest first, so that <kind>.bundle.json is not read as a kind's
// bundle.
var widgetFileEnds = []string{bundleFileEnd, handlesEnd, bundleEnd}

// A use of a widget kind: the file of the lesson or the task that stands on it, the major version
// of the kind's scene schema it names, and whether a step of it hides a part.
type kindUse struct {
	path  string
	major formatv0.SceneSchema
	hides bool
}

// kindsOf gives the widget kinds that the module's lessons and tasks stand on, each with its uses in
// the order of their paths: the kind of each interactive segment of a lesson, and of a task's
// widget.
func kindsOf(p parts) map[formatv0.WidgetName][]kindUse {
	kinds := map[formatv0.WidgetName][]kindUse{}
	for _, path := range slices.Sorted(maps.Keys(p.lessons)) {
		for _, segment := range p.lessons[path].Segments {
			if i := segment.Interactive; i != nil {
				hides := slices.ContainsFunc(i.Walkthrough.Steps, func(s formatv0.WalkthroughStep) bool { return len(s.View.Hidden) > 0 })
				kinds[i.Kind] = append(kinds[i.Kind], kindUse{path, i.SceneSchema, hides})
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(p.tasks)) {
		if w := p.tasks[path].Widget; w != nil {
			kinds[w.Kind] = append(kinds[w.Kind], kindUse{path, w.SceneSchema, false})
		}
	}
	return kinds
}

// widgets checks module.widgets: for each widget kind that the module's lessons and tasks stand on,
// widgets/ holds its bundle, its bundle's file and its handles file, and nothing else; the bundle's
// file and the handles file are JSON valid against the widget protocol's schemas; and the bundle's
// file names the kind, the digest of the bundle, a version of the kind's scene schema whose major
// part is the scene_schema of every use of the kind, and a protocol of 1.3 or a later minor version
// where a step of a use hides a part, which only 1.3 says. That they are the files of the release of
// widgets the module pins is modules' gate's to check.
func (c *checker) widgets(p parts) error {
	kinds := kindsOf(p)
	held := map[string]bool{}
	for _, file := range c.files {
		if strings.HasPrefix(file, widgetsFolder) {
			held[file] = true
		}
	}
	for _, file := range slices.Sorted(maps.Keys(held)) {
		name := strings.TrimPrefix(file, widgetsFolder)
		kind, ok := kindOfFile(name)
		switch {
		case !ok:
			c.add(RuleWidgets, file, 0, 0, "", "is no file of a widget kind: widgets/ holds <kind>.html, <kind>.bundle.json and <kind>.handles.json")
		case !hasKey(kinds, kind):
			c.add(RuleWidgets, file, 0, 0, "", fmt.Sprintf("is a file of the widget kind %s, which no lesson or task of the module stands on", kind))
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(kinds)) {
		uses := kinds[kind]
		bundle, bundleFile, handles := widgetsFolder+string(kind)+bundleEnd, widgetsFolder+string(kind)+bundleFileEnd, widgetsFolder+string(kind)+handlesEnd
		var missing []string
		for _, file := range []string{bundle, bundleFile, handles} {
			if !held[file] {
				missing = append(missing, file)
			}
		}
		if len(missing) > 0 {
			c.add(RuleWidgets, uses[0].path, 0, 0, "",
				fmt.Sprintf("stands on the widget kind %s, and the module holds no %s", kind, strings.Join(missing, ", ")))
			continue
		}
		if _, err := c.widgetJSON(handles, "handles.schema.json"); err != nil {
			return err
		}
		value, err := c.widgetJSON(bundleFile, "bundle.schema.json")
		if err != nil {
			return err
		}
		if value == nil {
			continue
		}
		data, err := fs.ReadFile(c.fsys, bundle)
		if err != nil {
			return err
		}
		c.bundleFile(kind, uses, bundleFile, value, canonical.Digest(data))
	}
	return nil
}

// kindOfFile gives the widget kind of a file of widgets/ by its name there, and false when the name
// is of no kind's file.
func kindOfFile(name string) (formatv0.WidgetName, bool) {
	for _, end := range widgetFileEnds {
		if kind, ok := strings.CutSuffix(name, end); ok && kind != "" && !strings.Contains(kind, "/") {
			return formatv0.WidgetName(kind), true
		}
	}
	return "", false
}

// widgetJSON reads a JSON file of widgets/ against a schema of the widget protocol, and gives its
// value, or nil, with a breach of module.widgets, when it is no JSON or the schema refuses it.
func (c *checker) widgetJSON(file, schemaFile string) (any, error) {
	data, err := fs.ReadFile(c.fsys, file)
	if err != nil {
		return nil, err
	}
	value, err := canonical.Parse(data)
	if err != nil {
		c.add(RuleWidgets, file, 0, 0, "", fmt.Sprintf("is no JSON: %v", err))
		return nil, nil
	}
	if errs := schema.ValidateProtocol(schemaFile, value); len(errs) > 0 {
		lines := make([]string, len(errs))
		for i, e := range errs {
			lines[i] = e.String()
		}
		c.add(RuleWidgets, file, 0, 0, "", fmt.Sprintf("is not valid against %s of the widget protocol: %s", schemaFile, strings.Join(lines, "; ")))
		return nil, nil
	}
	return value, nil
}

// bundleFile checks what a bundle's file that its schema accepts names against its kind, the digest
// of its bundle and the uses of the kind: their scene schema, and the protocol where a step hides a
// part.
func (c *checker) bundleFile(kind formatv0.WidgetName, uses []kindUse, file string, value any, digest formatv0.Digest) {
	fields, _ := value.(map[string]any)
	named, _ := fields["kind"].(string)
	if named != string(kind) {
		c.add(RuleWidgets, file, 0, 0, "#/kind", fmt.Sprintf("names the kind %s: it is the file of the kind %s", named, kind))
	}
	if given, _ := fields["digest"].(string); given != string(digest) {
		c.add(RuleWidgets, file, 0, 0, "#/digest", fmt.Sprintf("names the digest %s, and %s%s has %s", given, kind, bundleEnd, digest))
	}
	version, _ := fields["kind_version"].(string)
	majorText, _, _ := strings.Cut(version, ".")
	major, _ := strconv.ParseInt(majorText, 10, 64)
	for _, use := range uses {
		if int64(use.major) != major {
			c.add(RuleWidgets, use.path, 0, 0, "",
				fmt.Sprintf("names the scene_schema %d of %s, and its bundle's file the version %s of its scene schema", use.major, kind, version))
		}
		if protocol, _ := fields["protocol"].(string); use.hides && !speaksHidden(protocol) {
			c.add(RuleWidgets, use.path, 0, 0, "",
				fmt.Sprintf("hides a part of a scene of %s in a step's view, and its bundle speaks the widget protocol %s, which has no hidden: 1.3 or later has it", kind, protocol))
		}
	}
}

// speaksHidden says whether a bundle of the widget protocol version given, MAJOR.MINOR, lays a step
// with parts hidden: 1.3 or a later minor version of 1.
func speaksHidden(protocol string) bool {
	majorText, minorText, _ := strings.Cut(protocol, ".")
	minor, err := strconv.Atoi(minorText)
	return majorText == "1" && err == nil && minor >= 3
}

// widgetNumbers checks module.widget-numbers: every number in a file of a part that the package
// holds, at a place whose every subschema holds a description alone — a widget kind's JSON, which
// the format's schemas do not hold — is an integer within ±(2^53 − 1), which the canonical text
// writes. The scene vectors are no part of the package.
func (c *checker) widgetNumbers() {
	for _, file := range slices.Sorted(maps.Keys(c.parts)) {
		r, _, _ := rowOf(file)
		if r.part == partSceneVectors {
			continue
		}
		for _, found := range schema.DescribedOnly(r.part+".schema.json", c.parts[file]) {
			if at, number, ok := firstUnwritable(found.Value, found.At); ok {
				c.add(RuleWidgetNumbers, file, 0, 0, at,
					fmt.Sprintf("holds %v, in JSON by a schema the format does not hold: a number there is an integer within ±(2^53 − 1), which the canonical text writes", number))
			}
		}
	}
}

// firstUnwritable gives the place and the value of the first number in a JSON value of the reader of
// YAML that is no integer within ±(2^53 − 1), in the order of the places.
func firstUnwritable(value any, at []string) (string, any, bool) {
	switch v := value.(type) {
	case int64:
		if v < -canonical.MaxInteger || v > canonical.MaxInteger {
			return schema.Pointer(at), v, true
		}
	case float64:
		if v != math.Trunc(v) || math.Abs(v) > canonical.MaxInteger {
			return schema.Pointer(at), v, true
		}
	case []any:
		for i, element := range v {
			if place, number, ok := firstUnwritable(element, append(slices.Clone(at), strconv.Itoa(i))); ok {
				return place, number, true
			}
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if place, number, ok := firstUnwritable(v[key], append(slices.Clone(at), key)); ok {
				return place, number, true
			}
		}
	}
	return "", nil, false
}

// optionKeys gives the breach of task.option-keys by a choice with option keys, as a task on a widget
// has: they name each option of the choice once, as written, and nothing else; no two of them stand
// for the same JSON value; and none holds a number that is no integer, which no proof holds.
func optionKeys(slot verdict.AnswerSlot) []slotBreach {
	keys := slot.Check.OptionKeys
	if len(keys) == 0 {
		return nil
	}
	options := slot.ChoiceOptions()
	named := map[formatv0.Text]bool{}
	written := map[string]bool{}
	for k, entry := range keys {
		tokens := []string{"check", "option_keys", strconv.Itoa(k)}
		text, ok := canonicalJSON(entry.Key)
		switch {
		case !slices.Contains(options, entry.Option):
			return []slotBreach{{RuleTaskOptionKeys, append(tokens, "option"), fmt.Sprintf("the option %s is none of the choice's options as written", entry.Option)}}
		case named[entry.Option]:
			return []slotBreach{{RuleTaskOptionKeys, append(tokens, "option"), fmt.Sprintf("the option %s has a key twice", entry.Option)}}
		case !ok:
			return []slotBreach{{RuleTaskOptionKeys, append(tokens, "key"), "the key holds a number that is no integer within ±(2^53 − 1), which no proof holds"}}
		case written[text]:
			return []slotBreach{{RuleTaskOptionKeys, append(tokens, "key"), fmt.Sprintf("the key %s stands for an option before it too: no two options stand for the same", text)}}
		}
		named[entry.Option] = true
		written[text] = true
	}
	for _, option := range options {
		if !named[option] {
			return []slotBreach{{RuleTaskOptionKeys, []string{"check", "option_keys"}, fmt.Sprintf("the option %s has no key", option)}}
		}
	}
	return nil
}

// canonicalJSON gives the canonical text of a JSON value of a widget kind, and false when it holds
// what the canonical text cannot write: a number that is no integer within ±(2^53 − 1).
func canonicalJSON(raw json.RawMessage) (string, bool) {
	value, err := canonical.Parse(raw)
	if err != nil {
		return "", false
	}
	text, err := canonical.Text(integral(value))
	return string(text), err == nil
}

// integral gives a JSON value with every double that is an integer within ±(2^53 − 1) as that
// integer: 2.0 is the integer 2, as JSON reads it.
func integral(value any) any {
	switch v := value.(type) {
	case []any:
		for i, element := range v {
			v[i] = integral(element)
		}
	case map[string]any:
		for key, member := range v {
			v[key] = integral(member)
		}
	case float64:
		if v == math.Trunc(v) && math.Abs(v) <= canonical.MaxInteger {
			return int64(v)
		}
	}
	return value
}

// answeredByState says whether a task has an answer slot bound widget, whose check of state reads
// the state its widget reports.
func answeredByState(task formatv0.Task) bool {
	for i, item := range task.Items {
		slots, _ := slotsOf(item, i)
		if slices.ContainsFunc(slots, func(s verdict.AnswerSlot) bool { return s.Binding == string(formatv0.AnswerSlotBindingWidget) }) {
			return true
		}
	}
	return false
}

// sceneVectorPath gives the path of the scene vectors of a task by its local ID.
func sceneVectorPath(id string) string {
	return "scene-vectors/" + id + ".yaml"
}

// sceneVectors checks task.scene-vectors and task.state-predicate: a task with an answer slot bound
// widget has its scene vectors, every file of scene vectors is of such a task, and the predicate of
// the task's check of state gives True on the task's scene and each state of its vectors that meets
// the goal, and False on each that does not. The predicate runs with ctx and the limits of a
// predicate, as a verdict runs it.
func (c *checker) sceneVectors(ctx context.Context, p parts) error {
	for _, file := range slices.Sorted(maps.Keys(p.sceneVectors)) {
		id := strings.TrimSuffix(path.Base(file), ".yaml")
		if task, ok := p.tasks[taskPath(id)]; !ok || !answeredByState(task) {
			c.add(RuleTaskSceneVectors, file, 0, 0, "", fmt.Sprintf("no task %s of the module has an answer slot bound widget", id))
		}
	}
	for _, file := range slices.Sorted(maps.Keys(p.tasks)) {
		task := p.tasks[file]
		if !answeredByState(task) {
			continue
		}
		id := strings.TrimSuffix(path.Base(file), ".yaml")
		vectors, ok := p.sceneVectors[sceneVectorPath(id)]
		if !ok {
			c.add(RuleTaskSceneVectors, file, 0, 0, "", fmt.Sprintf("has an answer slot bound widget and no %s", sceneVectorPath(id)))
			continue
		}
		if err := c.statePredicate(ctx, file, task, vectors); err != nil {
			return err
		}
	}
	return nil
}

// statePredicate checks task.state-predicate on a task answered by its widget's state and its scene
// vectors: the predicate gives True, correct, on each state that meets the goal, and False, not_yet,
// on each that does not — an error, a result that is not a bool or a state it cannot read is
// neither. Its error is that of ctx done.
func (c *checker) statePredicate(ctx context.Context, file string, task formatv0.Task, vectors formatv0.SceneVectors) error {
	for i, item := range task.Items {
		slots, places := slotsOf(item, i)
		for n, slot := range slots {
			if slot.Check.Kind != formatv0.CheckKindState {
				continue
			}
			var scene json.RawMessage
			if task.Widget != nil {
				scene = task.Widget.Scene
			}
			for k, vector := range vectors.States {
				_, v, err := verdict.HoldsState(ctx, slot.Check, scene, vector.State)
				if err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					// The schema holds a state check to its predicate, and the reader of YAML gives
					// the scene as JSON, so what is left is a scene with a number that is no
					// integer: the scene is JSON that only the kind's scene schema describes, so it
					// breaks module.widget-numbers, and this rule waits for it.
					return nil
				}
				want := verdict.NotYet
				if vector.Meets {
					want = verdict.Correct
				}
				if v.Verdict != want {
					c.add(RuleTaskStatePredicate, file, 0, 0, at(slices.Concat(places[n], []string{"check", "predicate"})...),
						fmt.Sprintf("the predicate gives %s on state %d of %s, which %s the goal", said(v), k+1, sceneVectorPath(string(task.ID)), meets(vector.Meets)))
				}
			}
		}
	}
	return nil
}

func meets(yes bool) string {
	if yes {
		return "meets"
	}
	return "does not meet"
}
