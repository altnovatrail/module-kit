package schema

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// files is schemas/ of spec.Format at the tag go.mod requires, byte for byte (TestSchemasAreSpecs).
//
//go:embed schemas/*.schema.json
var files embed.FS

// protocolFiles are the schemas of the widget protocol that a module's files of a widget kind and
// the list of withdrawn bundles are read by, of schemas/ of spec.WidgetProtocol at the same tag,
// byte for byte, with the schema they refer to (TestProtocolSchemasAreSpecs).
//
//go:embed protocol/*.schema.json
var protocolFiles embed.FS

// The folders of the two sets of schemas.
const (
	formatFolder   = "schemas"
	protocolFolder = "protocol"
)

// An Error is one keyword that fails, at the place where the schema holding it applies, as an
// example of the format names it: the object for required, unevaluatedProperties and the other
// keywords of an object, the array for those of an array, and the value for type, pattern and the
// other keywords of a value.
type Error struct {
	Keyword string
	// The place in the value, token by token from its root: the name of a member, or the index of
	// an element in decimal digits. Pointer writes it as a JSON Pointer.
	Location []string
	Message  string
}

// Pointer gives the place of the error as a JSON Pointer in URI fragment form, as the first line
// of an invalid example writes it: #/answer_slots/0.
func (e Error) Pointer() string {
	return Pointer(e.Location)
}

func (e Error) String() string {
	return e.Keyword + " at " + e.Pointer() + ": " + e.Message
}

// Keywords are the keywords that a schema of the format uses, and so the only ones an Error may
// name, in the order the format's text lists them; a test holds the list to the text.
var Keywords = []string{
	"$schema", "$id", "$ref", "$defs", "$comment",
	"allOf", "anyOf", "oneOf", "not", "if", "then", "else", "prefixItems", "items", "contains", "properties",
	"patternProperties", "additionalProperties", "propertyNames", "unevaluatedProperties",
	"type", "enum", "const", "multipleOf", "maximum", "exclusiveMaximum", "minimum", "exclusiveMinimum", "maxLength",
	"minLength", "pattern", "maxItems", "minItems", "uniqueItems", "maxProperties", "minProperties", "required",
	"dependentRequired",
	"title", "description", "default", "deprecated", "readOnly", "writeOnly", "examples", "format",
	"x-open", "x-text",
}

// Validate checks value against the schema at location: the name of a schema's file, such as
// task.schema.json, or that name with a JSON Pointer to a subschema in it as its fragment, such as
// task.schema.json#/$defs/check. value is a JSON value as the reader of YAML gives it:
// map[string]any, []any, string, int64, float64, bool or nil. It gives every keyword that fails,
// and none when the value is valid. Each schema is compiled once, and Validate may be called from
// many goroutines at once.
//
// A location that names no schema of the format, and a schema that does not compile, are faults in
// module-kit rather than in the value, and Validate panics on them, as regexp.MustCompile does.
func Validate(location string, value any) []Error {
	return format().validate(location, value)
}

// ValidateProtocol checks value against a schema of the widget protocol, as Validate does against
// one of the format: bundle.schema.json, handles.schema.json or withdrawn-bundles.schema.json.
func ValidateProtocol(location string, value any) []Error {
	return protocol().validate(location, value)
}

// Files names the schemas of the format, as schemas/ of spec.Format names them.
func Files() []string {
	return names(files, formatFolder)
}

// ProtocolFiles names the schemas of the widget protocol that the copy holds.
func ProtocolFiles() []string {
	return names(protocolFiles, protocolFolder)
}

func names(fsys fs.FS, folder string) []string {
	// The pattern is well formed, and fs.Glob fails on nothing else.
	found, _ := fs.Glob(fsys, folder+"/*.schema.json")
	for i, name := range found {
		found[i] = path.Base(name)
	}
	return found
}

var (
	format   = sync.OnceValue(func() *set { return newSet(files, formatFolder) })
	protocol = sync.OnceValue(func() *set { return newSet(protocolFiles, protocolFolder) })
)

// A schema once compiled is read without a lock; the compiler, which is not safe from many
// goroutines, is held by mu.
type set struct {
	compiler *jsonschema.Compiler
	ids      map[string]string // the $id of each schema, by the name of its file
	docs     map[string]any    // each schema as JSON, by the name of its file
	mu       sync.Mutex
	schemas  sync.Map // *jsonschema.Schema by location
	patterns sync.Map // *regexp.Regexp by the key of patternProperties
}

// newSet adds every schema of the folder in fsys to a compiler. A reference between schemas resolves
// against the $id of the schema it stands in, so each schema is added by its own $id, which ends in
// the name of its file, and the compiler loads nothing else: its loader reads only file: URLs, and
// no schema of the format has one.
func newSet(fsys fs.FS, folder string) *set {
	s := &set{compiler: jsonschema.NewCompiler(), ids: map[string]string{}, docs: map[string]any{}}
	s.compiler.RegisterVocabulary(propertyNames)
	s.compiler.AssertVocabs()
	for _, name := range names(fsys, folder) {
		data, err := fs.ReadFile(fsys, folder+"/"+name)
		if err != nil {
			panic(err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			panic(fmt.Sprintf("schema: %s: %v", name, err))
		}
		root, _ := doc.(map[string]any)
		id, _ := root["$id"].(string)
		if path.Base(id) != name {
			panic(fmt.Sprintf("schema: %s has the $id %q, which does not end in its name", name, id))
		}
		if err := s.compiler.AddResource(id, doc); err != nil {
			panic(fmt.Sprintf("schema: %s: %v", name, err))
		}
		s.ids[name] = id
		s.docs[name] = doc
	}
	return s
}

func (s *set) validate(location string, value any) []Error {
	err := s.schema(location).Validate(value)
	if err == nil {
		return nil
	}
	verr, ok := err.(*jsonschema.ValidationError)
	if !ok {
		panic(fmt.Sprintf("schema: %s: %v", location, err))
	}
	return collect(verr, nil)
}

func (s *set) schema(location string) *jsonschema.Schema {
	name, fragment, hasFragment := strings.Cut(location, "#")
	id, ok := s.ids[name]
	if !ok {
		panic(fmt.Sprintf("schema: %s is no schema of the set", location))
	}
	if hasFragment {
		id += "#" + fragment
	}
	if sch, ok := s.schemas.Load(location); ok {
		return sch.(*jsonschema.Schema)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if sch, ok := s.schemas.Load(location); ok {
		return sch.(*jsonschema.Schema)
	}
	sch, err := s.compiler.Compile(id)
	if err != nil {
		panic(fmt.Sprintf("schema: %s: %v", location, err))
	}
	s.schemas.Store(location, sch)
	return sch
}

// Decode reads a JSON value, as the reader of YAML gives it, into a Go type strictly: a field that
// the type does not know is an error. A reader of the format checks a value against its schema
// first, and only then reads it by its type of formatv0.
func Decode[T any](value any) (T, error) {
	var t T
	data, err := json.Marshal(value)
	if err != nil {
		return t, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&t); err != nil {
		return t, fmt.Errorf("not of the type %T: %v", t, err)
	}
	return t, nil
}

// ValueOf gives a Go value, such as a part as its type of formatv0 holds it, as the reader of YAML
// gives a JSON value: map[string]any, []any, string, int64 for a number without a fraction or an
// exponent, float64 for another, bool or nil. A part of formatv0 holds only strings, integers,
// booleans and lists and maps of them, so it is always JSON; a value that encoding/json does not
// write, such as a NaN, is a fault of module-kit, and ValueOf panics.
func ValueOf(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("schema: %T is no JSON: %v", value, err))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var v any
	// The text is what json.Marshal has just written.
	_ = decoder.Decode(&v)
	return numbers(v)
}

// numbers puts int64 or float64 in the place of each json.Number, in the maps and slices of v
// themselves.
func numbers(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for key, member := range v {
			v[key] = numbers(member)
		}
	case []any:
		for i, element := range v {
			v[i] = numbers(element)
		}
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		// json.Marshal writes a float64 that it can read back.
		f, _ := v.Float64()
		return f
	}
	return v
}
