package openview

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/translation"
	"github.com/altnovatrail/module-kit/verdict"
)

// TextLanguage gives the text language of a module whose manifest names languages for a screen in
// the language screen, a tag of BCP 47: the module's language that the Lookup of RFC 4647 finds
// among its explanation language and the languages of its translations — the tag, then the tag
// cut by its last subtag, and by a subtag of one character left last, with no regard to case, so
// that ru-RU finds ru —, as the manifest writes it; and the explanation language when none is
// found, or screen is empty. Whether screen is a well-formed tag is the caller's to check.
func TextLanguage(languages formatv0.Languages, screen string) formatv0.LanguageTag {
	held := append([]formatv0.LanguageTag{languages.Explanation}, languages.Translations...)
	for tag := strings.ToLower(screen); tag != ""; {
		if i := slices.IndexFunc(held, func(l formatv0.LanguageTag) bool { return strings.ToLower(string(l)) == tag }); i >= 0 {
			return held[i]
		}
		cut := strings.LastIndex(tag, "-")
		if cut < 0 {
			break
		}
		tag = tag[:cut]
		if last := strings.LastIndex(tag, "-"); last >= 0 && len(tag)-last == 2 {
			tag = tag[:last]
		}
	}
	return languages.Explanation
}

// InLanguage gives the canonical view of a module, view, in language: each part that holds a text
// with the texts of the module's translation into language at their places, as the module format
// lays a translation over its base — a choice of a task keyed by the option of that language at
// the place of the base's key —, and without the member translations, so that the open view of a
// part of it, and an instance of a template of it by template.Instance, are in that language. The
// IDs, keys, numbers, instances and the device part are the base's. Of the explanation language,
// or a language the module has no translation into, it is view without its translations: the
// caller finds the language by TextLanguage. view is left as it is; what the view in a language
// does not translate — the instances, the tiers, the areas, a part with no translation — it shares
// with view, so a caller that changes either copies it first.
//
// The error is a translation that does not hold the texts of its part at their places, which a
// package that module-kit built or read never has.
func InLanguage(view formatv0.CanonicalView, language formatv0.LanguageTag) (formatv0.CanonicalView, error) {
	t, ok := view.Translations[language]
	out := view
	out.Translations = nil
	if !ok {
		return out, nil
	}
	var err error
	manifest, err := translatedPart("manifest", view.Manifest, &t.Manifest, err)
	out.Manifest = manifest
	out.SkillGraph, err = translatedOnce("skill-graph", view.SkillGraph, t.SkillGraph, err)
	out.Traps, err = translatedOnce("traps", view.Traps, t.Traps, err)
	out.Techniques, err = translatedOnce("techniques", view.Techniques, t.Techniques, err)
	out.Classes, err = translatedOnce("classes", view.Classes, t.Classes, err)
	out.SolvingSteps, err = translatedOnce("solving-steps", view.SolvingSteps, t.SolvingSteps, err)
	out.ReadingList, err = translatedOnce("reading-list", view.ReadingList, t.ReadingList, err)
	out.Memo, err = translatedOnce("memo", view.Memo, t.Memo, err)
	out.Tasks, err = translatedMany("task", view.Tasks, t.Tasks, err)
	out.Lessons, err = translatedMany("lesson", view.Lessons, t.Lessons, err)
	if err != nil {
		return formatv0.CanonicalView{}, fmt.Errorf("openview: the translation into %s: %w", language, err)
	}
	return out, nil
}

// translatedPart gives part, the value of base, in the language of given, the value of its
// translation, or base itself when given is nil, or the error err, which it passes on.
func translatedPart[T any](part string, base T, given *json.RawMessage, err error) (T, error) {
	if err != nil || given == nil {
		return base, err
	}
	value, problems := translation.In(part, schema.ValueOf(base), schema.ValueOf(*given))
	if len(problems) > 0 {
		said := make([]string, len(problems))
		for i, p := range problems {
			said[i] = p.Pointer + ": " + p.Message
		}
		return base, fmt.Errorf("the %s: %s", part, strings.Join(said, "; "))
	}
	return schema.Decode[T](value)
}

// translatedOnce is translatedPart of a part that a module has once, or none of, when base is nil.
func translatedOnce[T any](part string, base *T, given *json.RawMessage, err error) (*T, error) {
	if base == nil {
		return nil, err
	}
	in, err := translatedPart(part, *base, given, err)
	return &in, err
}

// translatedMany is translatedPart of each entry of a part that a module has many of, by its local
// ID: the tasks or the lessons.
func translatedMany[K ~string, T any](part string, base map[K]T, given map[K]json.RawMessage, err error) (map[K]T, error) {
	if base == nil {
		return nil, err
	}
	out := make(map[K]T, len(base))
	for _, id := range slices.Sorted(maps.Keys(base)) {
		entry := base[id]
		var g *json.RawMessage
		if text, ok := given[id]; ok {
			g = &text
		}
		out[id], err = translatedPart(part, entry, g, err)
	}
	return out, err
}

// BaseOption gives the option of base, a task, at the place of option among the options of the
// answer slot at slot of the item at item of translated, the same task in a language, as
// verdict.AnswerSlots orders an item's answer slots: a choice is judged by the place of its option
// in every language, so what is kept of a tap is the base's option there, which needs no language
// to be judged again. option is as the task in the language writes it. False when the place names
// no choice, or option is none of its options.
func BaseOption(base, translated formatv0.Task, item, slot int, option formatv0.Text) (formatv0.Text, bool) {
	if item < 0 || item >= len(base.Items) || item >= len(translated.Items) {
		return "", false
	}
	was, is := verdict.AnswerSlots(base.Items[item]), verdict.AnswerSlots(translated.Items[item])
	if slot < 0 || slot >= len(was) || slot >= len(is) {
		return "", false
	}
	options, baseOptions := is[slot].ChoiceOptions(), was[slot].ChoiceOptions()
	at := slices.Index(options, option)
	if at < 0 || at >= len(baseOptions) {
		return "", false
	}
	return baseOptions[at], true
}
