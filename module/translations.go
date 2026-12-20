package module

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/translation"
	"github.com/altnovatrail/module-kit/template"
)

// The rules of a module's translations: translations/ holds a folder for each language that the
// manifest names and for no other, each with a file for every file of a part that holds a text
// (RuleTranslations); each file holds the texts of its base at their places, and the part in its
// language passes the part's schema (RuleTranslationTexts); and the manifest names no translation
// into its explanation language (RuleManifestTranslations).
const (
	RuleTranslations         = "module.translations"
	RuleTranslationTexts     = "module.translation-texts"
	RuleManifestTranslations = "manifest.translations"
)

// manifestTranslations checks manifest.translations: languages.translations does not name the
// explanation language.
func (c *checker) manifestTranslations(path string, m formatv0.Manifest) {
	for i, language := range m.Languages.Translations {
		if language == m.Languages.Explanation {
			c.add(RuleManifestTranslations, path, 0, 0, at("languages", "translations", strconv.Itoa(i)),
				fmt.Sprintf("names %s, the explanation language, in which every text of the module stands already", language))
		}
	}
}

// A file of a part that holds a text, which every translation translates: its part, its value
// and the skeleton of its text places.
type translatable struct {
	part     string
	value    any
	skeleton any
}

// TranslationPath gives the path of the file of the translation into language that translates the
// file of a part at path, both from the module's folder.
func TranslationPath(language formatv0.LanguageTag, path string) string {
	return translationsFolder + string(language) + "/" + path
}

// translations checks module.translations and module.translation-texts on the module's translations,
// against the files of its parts, which every one passed, and holds every rule of the parts on the
// module in the language of each translation whose files break neither: the part in a language is
// its base with the translation's texts at their places. A breach there that the module itself
// does not have is reported in the file of the translation. The solvers do not run again: an
// instance of a template in a language is the translated template with the numbers of the base's.
// The error is that of ctx, or of a file that could not be read.
func (c *checker) translations(ctx context.Context, p parts) error {
	// The explanation language among them breaks manifest.translations, and asks for no folder.
	named := map[formatv0.LanguageTag]bool{}
	for _, language := range p.manifest.Languages.Translations {
		named[language] = language != p.manifest.Languages.Explanation
	}
	if len(p.manifest.Languages.Translations) == 0 && !slices.ContainsFunc(c.files, func(file string) bool { return strings.HasPrefix(file, translationsFolder) }) {
		return nil
	}
	bases := map[string]translatable{}
	for path, value := range c.parts {
		r, _, _ := rowOf(path)
		if r.part == partSceneVectors {
			continue
		}
		if skeleton := schema.Texts(r.part+".schema.json", value); skeleton != nil {
			bases[path] = translatable{r.part, value, skeleton}
		}
	}
	given := map[formatv0.LanguageTag]map[string]any{}
	unread := map[string]bool{}
	for _, file := range c.files {
		rest, ok := strings.CutPrefix(file, translationsFolder)
		if !ok {
			continue
		}
		language, base, inFolder := strings.Cut(rest, "/")
		switch {
		case !inFolder:
			c.add(RuleTranslations, file, 0, 0, "", "stands outside a folder of a language: "+translationsFolder+
				" holds a folder for each language of the manifest's languages.translations")
			continue
		case !named[formatv0.LanguageTag(language)]:
			c.add(RuleTranslations, file, 0, 0, "", fmt.Sprintf("is of the language %s, into which the manifest's languages.translations names no translation", language))
			continue
		case !hasKey(bases, base):
			c.add(RuleTranslations, file, 0, 0, "", fmt.Sprintf("translates %s, which is no file of a part of the module that holds a text", base))
			continue
		}
		data, err := fs.ReadFile(c.fsys, file)
		if err != nil {
			return err
		}
		value, read, err := c.read(file, data)
		if err != nil {
			return err
		}
		if !read {
			unread[file] = true
			continue
		}
		if given[formatv0.LanguageTag(language)] == nil {
			given[formatv0.LanguageTag(language)] = map[string]any{}
		}
		given[formatv0.LanguageTag(language)][base] = value
	}
	own := map[string]bool{}
	for _, b := range c.breaches {
		own[breachKey(b)] = true
	}
	for _, language := range slices.Sorted(maps.Keys(named)) {
		if !named[language] {
			continue
		}
		translated, whole := c.translatedParts(language, bases, given[language], unread)
		if !whole {
			continue
		}
		if err := c.inLanguage(ctx, p, language, translated, own); err != nil {
			return err
		}
	}
	return nil
}

// translatedParts checks the files of the translation into language, given by the paths of the
// files they translate, against bases, and gives the value of each part in that language by its
// path, and whether the translation is whole: every file there and breaking neither rule.
func (c *checker) translatedParts(language formatv0.LanguageTag, bases map[string]translatable, given map[string]any,
	unread map[string]bool) (map[string]any, bool) {
	translated := map[string]any{}
	whole := true
	for _, path := range slices.Sorted(maps.Keys(bases)) {
		base := bases[path]
		file := TranslationPath(language, path)
		value, ok := given[path]
		if !ok {
			whole = false
			if !unread[file] {
				c.add(RuleTranslations, path, 0, 0, "", fmt.Sprintf("holds a text, and %s is missing: a translation gives every text of the module", file))
			}
			continue
		}
		if problems := translation.Problems(base.skeleton, value); len(problems) > 0 {
			whole = false
			for _, problem := range problems {
				c.add(RuleTranslationTexts, file, 0, 0, problem.Pointer, problem.Message)
			}
			continue
		}
		part := translation.Of(base.part, base.value, base.skeleton, value)
		if errs := causes(schema.Validate(base.part+".schema.json", part)); len(errs) > 0 {
			whole = false
			for _, e := range errs {
				c.add(RuleTranslationTexts, file, 0, 0, e.Pointer(),
					fmt.Sprintf("in %s, %s does not pass the schema of %s: %s: %s", language, path, base.part, e.Keyword, e.Message))
			}
			continue
		}
		translated[path] = part
	}
	return translated, whole
}

// inLanguage holds every rule of the parts on the module in language: its parts, each file of a
// part that holds a text by its value in translated. A breach that the module itself has, own by
// breachKey, is not told again; any other stands at the path of its file in the folder of the
// language, as the format reports a rule broken in a language, whether or not a file of the
// translation stands there.
func (c *checker) inLanguage(ctx context.Context, base parts, language formatv0.LanguageTag, translated map[string]any, own map[string]bool) error {
	sub := &checker{fsys: c.fsys, files: c.files, parts: map[string]any{}}
	lp := newParts(false)
	for path, value := range c.parts {
		if part, ok := translated[path]; ok {
			value = part
		}
		sub.parts[path] = value
		r, _, _ := rowOf(path)
		lp.add(path, r.part, value)
	}
	maps.Copy(lp.media, base.media)
	for path, e := range base.templates {
		lp.templates[path] = sub.instancesIn(path, lp.tasks[path], e)
	}
	sub.withinPart(lp)
	if err := sub.betweenParts(ctx, lp); err != nil {
		return err
	}
	for _, b := range sub.breaches {
		if own[breachKey(b)] {
			continue
		}
		if b.Path != "" && b.Path != moduleFolder {
			b.Path = TranslationPath(language, b.Path)
		}
		c.breaches = append(c.breaches, b)
	}
	return nil
}

// instancesIn gives the instances of a template in a language: task, the template in that language,
// with the numbers of each of the base's instances, e. A template whose base breaks a rule of
// templates has none, and the same breaches. A string of the translation that holds a placeholder
// the numbers do not give breaks task.placeholders, and the template then has no instance.
func (c *checker) instancesIn(path string, task formatv0.Task, e *expansion) *expansion {
	in := &expansion{breaches: e.breaches, numbers: e.numbers}
	for _, n := range e.numbers {
		t, err := template.Instance(task, n)
		if err != nil {
			c.add(RuleTaskPlaceholders, path, 0, 0, "", fmt.Sprintf("on the instance %s: %v", template.Shown(*task.Template, n), err))
			return &expansion{}
		}
		in.instances = append(in.instances, instance{
			shown:   template.Shown(*task.Template, n),
			task:    t,
			invalid: causes(schema.Validate("task.schema.json", schema.ValueOf(t))),
		})
	}
	return in
}

// breachKey tells a breach from another by its rule, keyword, place and message.
func breachKey(b Breach) string {
	return strings.Join([]string{b.Rule, b.Keyword, b.Path, strconv.Itoa(b.Line), strconv.Itoa(b.Column), b.Pointer, b.Message}, "\x00")
}
