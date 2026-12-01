// Package config loads .tsk/config.toml and decodes each analyzer's table
// against the config type its script declares.
package config

import (
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"

	"github.com/alecthomas/errors"
	. "github.com/alecthomas/types/optional"
	ts "github.com/microsoft/TypeScript/tsc/shim/typescript"
	"github.com/pelletier/go-toml/v2"

	"github.com/alecthomas/tsk/internal/library"
	"github.com/alecthomas/tsk/internal/naming"
)

// FileName is the config file's name within the scripts directory.
const FileName = "config.toml"

// File is a parsed config file. Each top-level setting's help tag documents it
// in tsk config.
type File struct {
	// tsk get never writes versions here, so an import's version is one the
	// user chose by hand, and tsk get keeps it.
	Imports []library.Import `toml:"imports" help:"Linter libraries whose analyzers run, as repository[@version][//dir]. tsk get adds them and pins their versions in lock.toml; a version given here stays fixed."`
	// Replace maps imports, as ParseImport formats them without a version, to
	// directories relative to the config file.
	Replace    map[string]string `toml:"replace" help:"Imports, as repository[//dir], to load from local directories instead, relative to the directory holding the scripts directory. They are not fetched or locked."`
	Disable    []string          `toml:"disable" help:"Analyzers and groups that do not run. Naming an analyzer wins over naming its group."`
	DisableAll bool              `toml:"disable-all" help:"Turn every analyzer off except those enable names."`
	EnableAll  bool              `toml:"enable-all" help:"Turn every analyzer on except those disable names and those off by default."`
	// EnableLocal is how a project runs its own scripts without listing them,
	// usually with disable-all, so imports supply only what enable names.
	EnableLocal bool     `toml:"enable-local" help:"Turn on every analyzer defined in the scripts directory, rather than in an import, except those disable names and those off by default. Naming an analyzer or its group wins over this."`
	Enable      []string `toml:"enable" help:"Analyzers and groups that run. An analyzer off by default runs only if named itself, not by its group. Naming an analyzer wins over naming its group."`
	// LintGenerated keeps findings in generated files, which golangci-lint
	// also drops by default.
	LintGenerated bool     `toml:"lint-generated" help:"Report findings in generated files, which are skipped by default."`
	NoTests       bool     `toml:"no-tests" help:"Report no findings in _test.go files, as --no-test does."`
	SkipTests     []string `toml:"skip-tests" help:"Analyzers that report no findings in _test.go files."`
	// Exclude and ExcludePaths follow golangci-lint's linters.exclusions rules
	// and paths.
	Exclude      []Exclusion `toml:"exclude" help:"Findings to drop, as golangci-lint's exclusion rules: each sets linters and Go regular expressions for path, path-except, text, and source, which must all match. Paths are relative to the directory containing .tsk."`
	ExcludePaths []string    `toml:"exclude-paths" help:"Go regular expressions for file paths, relative to the directory containing .tsk, whose findings are all dropped."`
	// Root is the directory exclusion paths are relative to; the project
	// sets it after loading.
	Root string `toml:"-"`
	// Tables maps analyzer names to their raw tables.
	Tables map[string]map[string]any `toml:"-"`
}

// Setting documents a top-level setting.
type Setting struct {
	Key string
	Doc string
	// Default is the setting's zero value, with slices empty rather than nil.
	Default any
}

// Settings lists the top-level settings, which are not analyzer tables, from
// File's struct tags.
func Settings() []Setting {
	file := reflect.TypeFor[File]()
	settings := make([]Setting, 0, file.NumField())
	for field := range file.Fields() {
		key := field.Tag.Get("toml")
		if key == "-" {
			continue
		}
		value := reflect.Zero(field.Type)
		switch field.Type.Kind() { //nolint:exhaustive // Other kinds keep their zero value.
		case reflect.Slice:
			value = reflect.MakeSlice(field.Type, 0, 0)
		case reflect.Map:
			value = reflect.MakeMap(field.Type)
		}
		settings = append(settings, Setting{Key: key, Doc: field.Tag.Get("help"), Default: value.Interface()})
	}
	return settings
}

func isSetting(key string) bool {
	return slices.ContainsFunc(Settings(), func(setting Setting) bool { return setting.Key == key })
}

// Linter is what selecting an analyzer depends on.
type Linter struct {
	Name string
	// Group is the group the analyzer belongs to, or empty.
	Group string
	// Default is false for an analyzer that runs only when enable names it,
	// not its group, and not with enable-all.
	Default bool
	// Local is true for an analyzer defined in the scripts directory rather
	// than in an import.
	Local bool
}

// Enabled reports whether the config runs an analyzer. Naming the analyzer
// wins over naming its group, and disable wins over enable at each level.
func (f File) Enabled(linter Linter) bool {
	named := func(names []string) bool { return slices.Contains(names, linter.Name) }
	grouped := func(names []string) bool { return linter.Group != "" && slices.Contains(names, linter.Group) }
	switch {
	case named(f.Disable):
		return false
	case named(f.Enable):
		return true
	case !linter.Default:
		return false
	case grouped(f.Disable):
		return false
	case grouped(f.Enable):
		return true
	case f.EnableLocal && linter.Local:
		return true
	case f.EnableAll:
		return true
	case f.DisableAll:
		return false
	}
	return true
}

// Selection picks analyzers on the command line, over the config file's
// disable, disable-all and enable settings.
type Selection struct {
	Disable    []string `help:"Analyzers and groups that do not run." placeholder:"ANALYZER"`
	DisableAll bool     `help:"Turn every analyzer off except those named by --enable, whatever the config file enables." xor:"all"`
	Enable     []string `help:"Analyzers and groups that run, even if disabled by the config file. An analyzer off by default runs only if named itself." placeholder:"ANALYZER"`
}

// LintSelection is a Selection for lint, which applies the config file's, so
// it can also undo all of it.
type LintSelection struct {
	Selection `embed:""`
	EnableAll bool `help:"Turn every analyzer on except those named by --disable and those off by default, whatever the config file disables." xor:"all"`
}

// SelectLint returns the config with a lint selection applied over it.
func (f File) SelectLint(s LintSelection) File {
	if s.EnableAll {
		f.Disable, f.DisableAll, f.EnableAll, f.EnableLocal, f.Enable = nil, false, true, false, nil
	}
	return f.Select(s.Selection)
}

// TestSelection is a Selection for test, which can also name the only
// analyzers to test.
type TestSelection struct {
	Selection `embed:""`
	Analyzers []string `arg:"" optional:"" help:"Analyzers and groups to test, as if by --disable-all and --enable. Defaults to all."`
}

// SelectTest returns the config with a test selection applied over it.
func (f File) SelectTest(s TestSelection) File {
	if len(s.Analyzers) > 0 {
		s.DisableAll = true
		s.Enable = slices.Concat(s.Analyzers, s.Enable)
	}
	return f.Select(s.Selection)
}

// Select returns the config with a selection applied over it. --disable wins
// over --enable, which wins over --disable-all and the config file's lists.
func (f File) Select(s Selection) File {
	if s.DisableAll {
		f.Disable, f.DisableAll, f.EnableAll, f.EnableLocal, f.Enable = nil, true, false, false, nil
	}
	f.Enable = without(slices.Concat(f.Enable, s.Enable), s.Disable)
	f.Disable = slices.Concat(without(f.Disable, s.Enable), s.Disable)
	return f
}

func without(names, removed []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(removed, name) })
}

// Replacement returns the directory replacing an import, as written,
// relative to the config file.
func (f File) Replacement(imported library.Import) (dir string, ok bool) {
	dir, ok = f.Replace[unversioned(imported).String()]
	return dir, ok
}

// checkReplace requires each replacement to name an import, so a misspelt
// one is not silently ignored.
func (f File) checkReplace() error {
	for _, key := range slices.Sorted(maps.Keys(f.Replace)) {
		replaced, err := library.ParseImport(key)
		if err != nil {
			return errors.Wrap(err, "replace")
		}
		_, hasVersion := replaced.Version.Get()
		switch {
		case hasVersion:
			return errors.Errorf("replace %q: write the import without a version, as %q", key, unversioned(replaced))
		case f.Replace[key] == "":
			return errors.Errorf("replace %q: empty directory", key)
		case !slices.ContainsFunc(f.Imports, func(imported library.Import) bool { return unversioned(imported).String() == key }):
			return errors.Errorf("replace %q: not imported", key)
		}
	}
	return nil
}

func unversioned(imported library.Import) library.Import {
	imported.Version = None[string]()
	return imported
}

// Load parses a config file. A missing file is an empty config.
func Load(path string) (File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return File{Tables: map[string]map[string]any{}}, nil
	}
	if err != nil {
		return File{}, errors.Wrap(err, "read config")
	}
	return Parse(path, string(data))
}

// Parse parses config file contents; name is used in errors. Settings decode
// into typed fields, so the decoder checks them. Analyzer tables stay raw
// until their scripts' config types are known.
func Parse(name, text string) (File, error) {
	var file File
	if err := toml.Unmarshal([]byte(text), &file); err != nil {
		return File{}, decodeError(name, err)
	}
	var raw map[string]any
	if err := toml.Unmarshal([]byte(text), &raw); err != nil {
		return File{}, decodeError(name, err)
	}
	file.Tables = map[string]map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(raw)) {
		if isSetting(key) {
			continue
		}
		table, ok := raw[key].(map[string]any)
		if !ok {
			return File{}, errors.Errorf("%s: %q must be a table named after an analyzer", name, key)
		}
		file.Tables[key] = table
	}
	if err := library.CheckImports(file.Imports); err != nil {
		return File{}, errors.Wrapf(err, "%s", name)
	}
	if err := file.checkReplace(); err != nil {
		return File{}, errors.Wrapf(err, "%s", name)
	}
	if _, err := file.Excluder(); err != nil {
		return File{}, errors.Wrapf(err, "%s", name)
	}
	// Each combination below would silently ignore a setting.
	if file.EnableAll && file.DisableAll {
		return File{}, errors.Errorf("%s: enable-all and disable-all cannot both be true", name)
	}
	for _, both := range file.Enable {
		if slices.Contains(file.Disable, both) {
			return File{}, errors.Errorf("%s: %q is in both enable and disable", name, both)
		}
	}
	return file, nil
}

// decodeError locates a decoding error as file:line:column when the decoder
// knows the position.
func decodeError(name string, err error) error {
	var decode *toml.DecodeError
	if errors.As(err, &decode) {
		row, column := decode.Position()
		return errors.Errorf("%s:%d:%d: %s", name, row, column, decode.Error())
	}
	return errors.Wrapf(err, "parse %q", name)
}

// ValidateShape reports property names that cannot map to TOML keys.
func ValidateShape(shape ts.Shape) error {
	switch shape := shape.(type) {
	case ts.ArrayShape:
		return ValidateShape(shape.Element)
	case ts.RecordShape:
		return ValidateShape(shape.Element)
	case ts.ObjectShape:
		_, err := keys(shape)
		return err
	}
	return nil
}

// keys maps each TOML key to its property, validating nested shapes.
func keys(object ts.ObjectShape) (map[string]ts.Property, error) {
	properties := map[string]ts.Property{}
	for _, property := range object.Properties {
		key, err := naming.Kebab(property.Name)
		if err != nil {
			return nil, errors.WithStack(err)
		}
		if other, duplicate := properties[key]; duplicate {
			return nil, errors.Errorf("properties %q and %q both map to TOML key %q", other.Name, property.Name, key)
		}
		if err := ValidateShape(property.Shape); err != nil {
			return nil, err
		}
		properties[key] = property
	}
	return properties, nil
}

// Resolve decodes an analyzer's table and merges it over its defaults, which
// are the JSON-decoded config property. Without a shape, the table must be
// empty. Objects merge key by key; arrays replace.
func Resolve(analyzer string, shape ts.Shape, defaults any, table map[string]any) (any, error) {
	object, ok := shape.(ts.ObjectShape)
	if !ok {
		if len(table) > 0 {
			key := slices.Sorted(maps.Keys(table))[0]
			return nil, errors.Errorf("%s.%s: analyzer %q has no config", analyzer, key, analyzer)
		}
		return map[string]any{}, nil
	}
	base, _ := defaults.(map[string]any)
	return mergeObject(analyzer, object, base, table)
}

func mergeObject(path string, object ts.ObjectShape, defaults map[string]any, table map[string]any) (map[string]any, error) {
	properties, err := keys(object)
	if err != nil {
		return nil, err
	}
	merged := maps.Clone(defaults)
	if merged == nil {
		merged = map[string]any{}
	}
	for _, key := range slices.Sorted(maps.Keys(table)) {
		property, ok := properties[key]
		if !ok {
			return nil, errors.Errorf("%s.%s: unknown key", path, key)
		}
		value, err := decode(path+"."+key, property.Shape, merged[property.Name], table[key])
		if err != nil {
			return nil, err
		}
		merged[property.Name] = value
	}
	return merged, nil
}

func decode(path string, shape ts.Shape, defaults any, value any) (any, error) {
	switch shape := shape.(type) {
	case ts.StringShape:
		if text, ok := value.(string); ok {
			return text, nil
		}
		return nil, mismatch(path, "a string", value)
	case ts.NumberShape:
		switch number := value.(type) {
		case int64:
			return float64(number), nil
		case float64:
			return number, nil
		}
		return nil, mismatch(path, "a number", value)
	case ts.BooleanShape:
		if flag, ok := value.(bool); ok {
			return flag, nil
		}
		return nil, mismatch(path, "a boolean", value)
	case ts.EnumShape:
		if text, ok := value.(string); ok && slices.Contains(shape.Values, text) {
			return text, nil
		}
		return nil, mismatch(path, fmt.Sprintf("one of %q", shape.Values), value)
	case ts.ArrayShape:
		return decodeArray(path, shape, value)
	case ts.RecordShape:
		return decodeRecord(path, shape, defaults, value)
	case ts.ObjectShape:
		table, ok := value.(map[string]any)
		if !ok {
			return nil, mismatch(path, "a table", value)
		}
		base, _ := defaults.(map[string]any)
		return mergeObject(path, shape, base, table)
	}
	return nil, errors.Errorf("%s: unsupported shape %T", path, shape)
}

func decodeArray(path string, shape ts.ArrayShape, value any) (any, error) {
	items, ok := value.([]any)
	if !ok {
		return nil, mismatch(path, "an array", value)
	}
	decoded := make([]any, 0, len(items))
	for i, item := range items {
		element, err := decode(fmt.Sprintf("%s[%d]", path, i), shape.Element, nil, item)
		if err != nil {
			return nil, err
		}
		decoded = append(decoded, element)
	}
	return decoded, nil
}

// decodeRecord keeps keys as written, because they are data.
func decodeRecord(path string, shape ts.RecordShape, defaults any, value any) (any, error) {
	table, ok := value.(map[string]any)
	if !ok {
		return nil, mismatch(path, "a table", value)
	}
	base, _ := defaults.(map[string]any)
	merged := maps.Clone(base)
	if merged == nil {
		merged = map[string]any{}
	}
	for _, key := range slices.Sorted(maps.Keys(table)) {
		element, err := decode(path+"."+key, shape.Element, merged[key], table[key])
		if err != nil {
			return nil, err
		}
		merged[key] = element
	}
	return merged, nil
}

func mismatch(path, expected string, value any) error {
	return errors.Errorf("%s: expected %s, got %s", path, expected, describe(value))
}

func describe(value any) string {
	switch value.(type) {
	case string:
		return "a string"
	case int64, float64:
		return "a number"
	case bool:
		return "a boolean"
	case []any:
		return "an array"
	case map[string]any:
		return "a table"
	}
	return fmt.Sprintf("%T", value)
}
