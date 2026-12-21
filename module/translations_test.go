package module

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/altnovatrail/spec"
	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/internal/formattree"
	"github.com/altnovatrail/module-kit/internal/schema"
	"github.com/altnovatrail/module-kit/internal/yaml"
)

// translated gives fsys with a translation into language that gives every text of the module as
// its base has it, each file JSON, which is YAML, and the manifest naming the language: what a
// translator starts from, which breaks nothing the module does not.
func translated(t *testing.T, fsys fstest.MapFS, language string) fstest.MapFS {
	t.Helper()
	out := maps.Clone(fsys)
	for _, name := range slices.Sorted(maps.Keys(fsys)) {
		r, _, ok := rowOf(name)
		if !ok || r.part == "" || r.part == partSceneVectors {
			continue
		}
		value, err := yaml.Read(fsys[name].Data)
		if err != nil {
			t.Fatal(err)
		}
		if r.part == partManifest {
			manifest := value.(map[string]any)
			languages := manifest["languages"].(map[string]any)
			named, _ := languages["translations"].([]any)
			languages["translations"] = append(named, language)
			out[name] = jsonFile(t, manifest)
		}
		if skeleton := schema.Texts(r.part+".schema.json", value); skeleton != nil {
			out[TranslationPath(formatv0.LanguageTag(language), name)] = jsonFile(t, schema.TextsOf(skeleton))
		}
	}
	return out
}

func jsonFile(t *testing.T, value any) *fstest.MapFile {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: append(data, '\n')}
}

// Every valid example of a whole module, with a translation that gives its texts as they are, is
// accepted: the walk of the marks finds every text place, and every rule holds on the module in
// that language as on the module.
func TestTranslationOfEachExample(t *testing.T) {
	folders, err := formattree.Modules(spec.Format)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(folders)) {
		case_, ok := strings.CutPrefix(name, "examples/module/valid/")
		if !ok {
			continue
		}
		t.Run(case_, func(t *testing.T) {
			t.Parallel()
			fsys := translated(t, example(case_), "xx")
			report, err := Check(context.Background(), fsys)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Breaches) > 0 {
				t.Errorf("refused:\n%s", report)
			}
		})
	}
}

// What a translation breaks, by the place where each breach stands.
func TestTranslationBreaches(t *testing.T) {
	ru := example("with-translations")
	even, ladder := "translations/ru/tasks/even-or-odd.yaml", "translations/ru/tasks/ladder.yaml"
	for _, c := range []struct {
		name string
		fsys fstest.MapFS
		want []string
	}{
		{"a file outside a language's folder", with(ru, fstest.MapFS{"translations/notes.yaml": file("a: b\n")}),
			[]string{"translations/notes.yaml module.translations"}},
		{"a file that is no YAML is not missing too", with(ru, fstest.MapFS{even: file("a: [\n")}),
			[]string{even + ":2:1 not YAML"}},
		{"a text left out", with(ru, fstest.MapFS{even: file(strings.Replace(string(ru[even].Data), "solution:", "other:", 1))}),
			[]string{even + " #/other module.translation-texts", even + " #/solution module.translation-texts"}},
		{"a part that the translation makes invalid", with(ru, fstest.MapFS{even: file(strings.Replace(string(ru[even].Data),
			"options: [чётное, нечётное]", "options: [чётное, чётное]", 1))}),
			[]string{even + " #/items/0/answer_slots/0/options module.translation-texts"}},
		{"a key that leaks in the language", with(ru, fstest.MapFS{ladder: file(strings.Replace(string(ru[ladder].Data),
			"unknown: Сколько ступенек у лестницы.", "unknown: Их 7.", 1))}),
			[]string{ladder + " task.no-leaks"}},
		{"the explanation language translated", with(ru, fstest.MapFS{manifestPath: file(strings.Replace(string(ru[manifestPath].Data),
			"translations: [ru]", "translations: [ru, en]", 1))}),
			[]string{"manifest.yaml #/languages/translations/1 manifest.translations"}},
		{"a folder of the explanation language", with(ru, fstest.MapFS{"translations/en/manifest.yaml": ru["translations/ru/manifest.yaml"]}),
			[]string{"translations/en/manifest.yaml module.translations"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			report, err := Check(context.Background(), c.fsys)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, b := range report.Breaches {
				s := short(b)
				if i := strings.Index(s, " #/"); i >= 0 && b.Rule == RuleTaskNoLeaks {
					s = s[:i] + " " + b.Rule
				}
				got = append(got, s)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("refused by\n%s\nwant\n%s\nreport:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"), report)
			}
		})
	}
}

// A template in a language has the instances of its base, whose solver does not run again; a string
// of the translation with a placeholder that the numbers do not give breaks task.placeholders.
func TestTranslatedTemplate(t *testing.T) {
	fsys := translated(t, example("with-templates"), "xx")
	at := "translations/xx/tasks/missing-factor.yaml"
	if _, ok := fsys[at]; !ok {
		t.Fatalf("no %s among %v", at, slices.Sorted(maps.Keys(fsys)))
	}
	fsys[at] = file(strings.Replace(string(fsys[at].Data), "Write the missing number.", "Write {none}.", 1))
	report, err := Check(context.Background(), fsys)
	if err != nil {
		t.Fatal(err)
	}
	if got := shortReport(report); !slices.Equal(got, []string{at + " task.placeholders"}) ||
		!strings.Contains(report.Breaches[0].Message, "on the instance") {
		t.Errorf("refused by %v:\n%s", got, report)
	}
}

// The check stops with its context in the rules of a language as in those of the module.
func TestTranslationsStopWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Check(ctx, translated(t, example("with-templates"), "xx")); err == nil {
		t.Error("Check with a context that is done gives no error")
	}
}
