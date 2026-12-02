package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

const (
	specReference  = "https://pixxelhq.github.io/clay/spec/"
	migrationGuide = specReference + "#moving-to-clayv1"
	schemaV1URL    = "https://pixxelhq.github.io/clay/schema/v1.json"
	migrationHint  = "hint: to move this clay.yaml to clay/v1:\n" +
		"  1. set apiVersion: clay/v1, and add this first line so that your editor checks the file:\n" +
		"     # yaml-language-server: $schema=" + schemaV1URL + "\n" +
		"  2. remove the leading v from version: v1.2.3 becomes 1.2.3\n" +
		"  3. run 'clay dockerfile': it checks clay.yaml against the schema and lists each key to fix\n" +
		"  see " + migrationGuide
)

//go:embed schema/v1.json
var schemaV1JSON []byte

var schemas = map[string]*jsonschema.Schema{
	"clay/v1": mustCompile(schemaV1URL, schemaV1JSON),
}

var plainTypeNames = map[string]string{
	"null":    "empty",
	"array":   "a list",
	"object":  "a mapping",
	"string":  "text",
	"boolean": "true or false",
	"number":  "a number",
}

var patternRules = map[string]string{
	"name":    "must start with a lowercase letter, end with a lowercase letter or digit, and use only lowercase letters, digits, '-' and '_'",
	"version": "must be a semantic version such as 1.2.3 or 1.2.3-rc1, without a leading v or a +build part",
}

func mustCompile(url string, schemaJSON []byte) *jsonschema.Schema {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		panic(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(url, doc); err != nil {
		panic(err)
	}
	return compiler.MustCompile(url)
}

func supportedAPIVersions() string {
	versions := make([]string, 0, len(schemas))
	for version := range schemas {
		versions = append(versions, version)
	}
	slices.Sort(versions)
	return strings.Join(versions, ", ")
}

func validate(doc any) error {
	fields, ok := doc.(map[string]any)
	if !ok {
		return fmt.Errorf("%s must be a mapping, not %s\nhint: see the clay.yaml reference: %s", configFileName, plainTypeNames[jsonType(doc)], specReference)
	}

	apiVersion, ok := fields["apiVersion"]
	if !ok || apiVersion == nil || apiVersion == "" {
		return fmt.Errorf("%s has no apiVersion\n%s", configFileName, migrationHint)
	}
	schema, ok := schemas[fmt.Sprint(apiVersion)]
	if !ok {
		return fmt.Errorf("%s: apiVersion %q is not supported by this version of Clay; supported: %s\n"+
			"%s\nhint: for an apiVersion newer than clay/v1, upgrade Clay",
			configFileName, fmt.Sprint(apiVersion), supportedAPIVersions(), migrationHint)
	}

	err := schema.Validate(doc)
	var validationErr *jsonschema.ValidationError
	if !errors.As(err, &validationErr) {
		return err
	}

	printer := message.NewPrinter(language.English)
	var problems []string
	for _, leaf := range leafErrors(validationErr) {
		problems = append(problems, fmt.Sprintf("%s: %s", subjectAt(leaf.InstanceLocation), describe(leaf, printer)))
	}
	slices.Sort(problems)
	return fmt.Errorf("%s does not match the %s schema:\n  %s\nhint: see the clay.yaml reference: %s",
		configFileName, apiVersion, strings.Join(problems, "\n  "), specReference)
}

func describe(err *jsonschema.ValidationError, printer *message.Printer) string {
	switch k := err.ErrorKind.(type) {
	case *kind.Pattern:
		if rule, ok := patternRuleAt(err.InstanceLocation); ok {
			return rule
		}
	case *kind.Type:
		if rule, ok := patternRuleAt(err.InstanceLocation); ok {
			return rule
		}
		if k.Got == "number" && slices.Contains(k.Want, "string") {
			return "must be text, not a number; put the value in quotes so that YAML reads it as text"
		}
		want := make([]string, len(k.Want))
		for i, name := range k.Want {
			want[i] = plainTypeNames[name]
		}
		return fmt.Sprintf("must be %s, not %s", strings.Join(want, " or "), plainTypeNames[k.Got])
	}
	return err.ErrorKind.LocalizedString(printer)
}

func patternRuleAt(location []string) (string, bool) {
	if len(location) != 1 {
		return "", false
	}
	rule, ok := patternRules[location[0]]
	return rule, ok
}

func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	case string:
		return "string"
	case bool:
		return "boolean"
	default:
		return "number"
	}
}

func leafErrors(err *jsonschema.ValidationError) []*jsonschema.ValidationError {
	if len(err.Causes) == 0 {
		return []*jsonschema.ValidationError{err}
	}
	var leaves []*jsonschema.ValidationError
	for _, cause := range err.Causes {
		leaves = append(leaves, leafErrors(cause)...)
	}
	return leaves
}

// subjectAt names a location as inputs[0].format.
func subjectAt(location []string) string {
	var subject strings.Builder
	subject.WriteString(configFileName)
	for i, segment := range location {
		switch {
		case isIndex(segment):
			subject.WriteString("[" + segment + "]")
		case i == 0:
			subject.WriteString(": " + segment)
		default:
			subject.WriteString("." + segment)
		}
	}
	return subject.String()
}

func isIndex(segment string) bool {
	return segment != "" && strings.Trim(segment, "0123456789") == ""
}
