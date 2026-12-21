package openview_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/altnovatrail/spec"
	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/module-kit/modulepackage"
	"github.com/altnovatrail/module-kit/openview"
)

// The text language is the module's language that the Lookup of RFC 4647 finds for the screen's tag,
// as the manifest writes it, and the explanation language when it finds none.
func TestTextLanguage(t *testing.T) {
	languages := formatv0.Languages{Explanation: "en", Translations: []formatv0.LanguageTag{"ru", "pt-BR"}}
	for screen, want := range map[string]formatv0.LanguageTag{
		"":             "en",
		"en":           "en",
		"en-GB":        "en",
		"ru":           "ru",
		"ru-RU":        "ru",
		"RU-ru":        "ru",
		"ru-Cyrl-RU":   "ru",
		"pt-br":        "pt-BR",
		"pt-BR-x-mine": "pt-BR",
		"pt":           "en",
		"de-DE":        "en",
		"x-private":    "en",
		"r":            "en",
	} {
		if got := openview.TextLanguage(languages, screen); got != want {
			t.Errorf("TextLanguage(%q) = %s, want %s", screen, got, want)
		}
	}
	if got := openview.TextLanguage(formatv0.Languages{Explanation: "ru"}, "ru-RU"); got != "ru" {
		t.Errorf("a module with no translation: TextLanguage = %s", got)
	}
}

func withTranslations(t *testing.T) *modulepackage.Package {
	t.Helper()
	folder, err := fs.Sub(spec.Format, "vectors/packages/with-translations/module")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := modulepackage.Build(context.Background(), folder)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

// The view in a language lays the translation over each part: its texts are the language's, its
// choices keyed by the options of the language at the places of the base's, and its IDs, numbers
// and pictures but a translation's own the base's. The view itself is left as it is.
func TestInLanguage(t *testing.T) {
	pkg := withTranslations(t)
	before, _ := json.Marshal(pkg.View)
	ru, err := openview.InLanguage(pkg.View, "ru")
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(pkg.View); string(after) != string(before) {
		t.Error("InLanguage changed the view it was given")
	}
	if ru.Translations != nil {
		t.Errorf("the view in ru holds translations: %v", ru.Translations)
	}
	if ru.Manifest.Title != "Модуль с переводом" || ru.Manifest.ID != pkg.View.Manifest.ID || ru.Manifest.Bands[0].ID != pkg.View.Manifest.Bands[0].ID {
		t.Errorf("the manifest in ru is %+v", ru.Manifest)
	}
	task := ru.Tasks["even-or-odd"]
	check := task.Items[0].AnswerSlots[0].Check
	if string(task.Items[0].AnswerSlots[0].Options[0]) != "чётное" || check.Key == nil || *check.Key != "чётное" ||
		check.TrapValues[0].Value != "нечётное" {
		t.Errorf("the choice in ru is %+v", task.Items[0].AnswerSlots[0])
	}
	if task.Statement[0].Text == nil || !strings.HasPrefix(string(*task.Statement[0].Text), "Число") || task.ID != "even-or-odd" {
		t.Errorf("the task in ru is %+v", task)
	}
	for _, language := range []formatv0.LanguageTag{"en", "de"} {
		view, err := openview.InLanguage(pkg.View, language)
		if err != nil {
			t.Fatal(err)
		}
		want := pkg.View
		want.Translations = nil
		if !reflect.DeepEqual(view, want) {
			t.Errorf("the view in %s is not the base", language)
		}
	}
	open, err := openview.Task(task)
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := json.Marshal(open); !strings.Contains(string(text), "нечётное") || strings.Contains(string(text), "Ten fingers") {
		t.Errorf("the open view of the task in ru is %s", text)
	}
}

// A translation that does not hold its part's texts at their places is an error, not a view.
func TestInLanguageRefuses(t *testing.T) {
	pkg := withTranslations(t)
	view := pkg.View
	view.Translations = map[formatv0.LanguageTag]formatv0.ModuleTranslation{"ru": view.Translations["ru"]}
	broken := view.Translations["ru"]
	broken.Tasks = map[formatv0.TaskID]json.RawMessage{"even-or-odd": json.RawMessage(`{"statement":[]}`)}
	view.Translations["ru"] = broken
	if _, err := openview.InLanguage(view, "ru"); err == nil || !strings.Contains(err.Error(), "ru") {
		t.Errorf("InLanguage = %v", err)
	}
}

// The option of the base at the place of the one tapped in a language is the one that is kept.
func TestBaseOption(t *testing.T) {
	pkg := withTranslations(t)
	ru, err := openview.InLanguage(pkg.View, "ru")
	if err != nil {
		t.Fatal(err)
	}
	base, task := pkg.View.Tasks["even-or-odd"], ru.Tasks["even-or-odd"]
	for _, c := range []struct {
		item, slot int
		option     formatv0.Text
		want       formatv0.Text
		ok         bool
	}{
		{0, 0, "нечётное", "odd", true},
		{0, 0, "чётное", "even", true},
		{0, 0, "even", "", false},
		{0, 1, "чётное", "", false},
		{1, 0, "чётное", "", false},
		{-1, 0, "чётное", "", false},
	} {
		if got, ok := openview.BaseOption(base, task, c.item, c.slot, c.option); got != c.want || ok != c.ok {
			t.Errorf("BaseOption(%d, %d, %q) = %q, %t; want %q, %t", c.item, c.slot, c.option, got, ok, c.want, c.ok)
		}
	}
}
