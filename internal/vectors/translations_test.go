package vectors

import (
	"fmt"
	"path"
	"reflect"
	"strings"

	"github.com/altnovatrail/module-kit/internal/formattree"
	"github.com/altnovatrail/module-kit/internal/translation"
	"github.com/altnovatrail/module-kit/internal/yaml"
	"io/fs"
)

// translations passes a case of translations: part.yaml passes the schema of its part, and so does
// translated.yaml; translation.yaml holds the texts of part.yaml at their places and nothing else;
// and the part in the translation's language is translated.yaml, whatever the order of keys.
func translations(v vector) error {
	part := strings.Split(v.path, "/")[2]
	schemaFile := part + ".schema.json"
	base, err := readVector(v.fsys, path.Join(v.path, formattree.CasePart), schemaFile, partTypes[part].value())
	if err != nil {
		return err
	}
	want, err := readVector(v.fsys, path.Join(v.path, formattree.CaseTranslated), schemaFile, partTypes[part].value())
	if err != nil {
		return err
	}
	data, err := fs.ReadFile(v.fsys, path.Join(v.path, formattree.CaseTranslation))
	if err != nil {
		return err
	}
	given, err := yaml.Read(data)
	if err != nil {
		return fmt.Errorf("%s is refused by the YAML rules:\n%v", formattree.CaseTranslation, err)
	}
	got, problems := translation.In(part, base, given)
	if len(problems) > 0 {
		return fmt.Errorf("%s does not hold the texts of %s at their places: %v", formattree.CaseTranslation, formattree.CasePart, problems)
	}
	if !reflect.DeepEqual(got, want) {
		return differ("the part in the translation's language is", got, want)
	}
	return nil
}
