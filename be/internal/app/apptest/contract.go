package apptest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// The contract the sign-in app is built against, generated from contract/.
var openAPI struct {
	once sync.Once
	doc  map[string]any
	err  error
}

// OpenAPI returns the parsed contract/openapi.json.
func OpenAPI(t *testing.T) map[string]any {
	t.Helper()

	openAPI.once.Do(func() {
		openAPI.doc, openAPI.err = loadOpenAPI()
	})
	if openAPI.err != nil {
		t.Fatalf("load openapi.json: %v", openAPI.err)
	}

	return openAPI.doc
}

func loadOpenAPI() (map[string]any, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			break
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, fmt.Errorf("no go.work above the test's directory")
		}
		dir = parent
	}

	raw, err := os.ReadFile(filepath.Join(dir, "contract", "openapi.json"))
	if err != nil {
		return nil, err
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}

	return doc, nil
}

// APIRoutes lists the contract's routes as "METHOD /path".
func APIRoutes(t *testing.T) []string {
	t.Helper()

	var routes []string
	for path, operations := range asMap(OpenAPI(t)["paths"]) {
		for method := range asMap(operations) {
			routes = append(routes, strings.ToUpper(method)+" "+path)
		}
	}
	slices.Sort(routes)

	return routes
}

// CheckContract fails the test unless the response is one the contract allows for method and path:
// a listed status with a body matching its schema. A 400 with an empty body is the answer to a
// request the contract's schemas refuse, as Effect answers it.
func CheckContract(t *testing.T, method, path string, response Response) {
	t.Helper()

	path, _, _ = strings.Cut(path, "?")

	if response.StatusCode == http.StatusBadRequest && len(response.Body) == 0 {
		return
	}

	operation := asMap(asMap(asMap(OpenAPI(t)["paths"])[path])[strings.ToLower(method)])
	if operation == nil {
		t.Errorf("%s %s is not in the contract", method, path)
		return
	}

	answer := asMap(asMap(operation["responses"])[strconv.Itoa(response.StatusCode)])
	if answer == nil {
		t.Errorf("%s %s answered %d, which the contract does not list (body %s)", method, path, response.StatusCode, response.Body)
		return
	}

	schema := asMap(asMap(asMap(answer["content"])["application/json"])["schema"])
	if schema == nil {
		return
	}

	if !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Errorf("%s %s %d: Content-Type = %q, want application/json", method, path, response.StatusCode, response.Header.Get("Content-Type"))
	}

	var body any
	if err := json.Unmarshal(response.Body, &body); err != nil {
		t.Errorf("%s %s %d: body %s is not JSON", method, path, response.StatusCode, response.Body)
		return
	}

	if problem := validate(OpenAPI(t), schema, body, "body"); problem != "" {
		t.Errorf("%s %s %d: %s (body %s)", method, path, response.StatusCode, problem, response.Body)
	}
}

// validate checks value against the subset of JSON Schema the contract generator uses, and returns
// the first problem, or "".
func validate(doc, schema map[string]any, value any, at string) string {
	if ref, ok := schema["$ref"].(string); ok {
		name := strings.TrimPrefix(ref, "#/components/schemas/")

		return validate(doc, asMap(asMap(asMap(doc["components"])["schemas"])[name]), value, at)
	}

	if options, ok := schema["anyOf"].([]any); ok {
		for _, option := range options {
			if validate(doc, asMap(option), value, at) == "" {
				return ""
			}
		}

		return at + " matches none of its schemas"
	}

	if enum, ok := schema["enum"].([]any); ok && !slices.Contains(enum, value) {
		return fmt.Sprintf("%s = %v, want one of %v", at, value, enum)
	}

	switch schema["type"] {
	case "null":
		if value != nil {
			return at + " must be null"
		}
	case "string":
		text, ok := value.(string)
		if !ok {
			return at + " must be a string"
		}
		if min, ok := schema["minLength"].(float64); ok && utf8.RuneCountInString(text) < int(min) {
			return at + " is too short"
		}
		if max, ok := schema["maxLength"].(float64); ok && utf8.RuneCountInString(text) > int(max) {
			return at + " is too long"
		}
	case "object":
		return validateObject(doc, schema, value, at)
	}

	return ""
}

func validateObject(doc, schema map[string]any, value any, at string) string {
	object, ok := value.(map[string]any)
	if !ok {
		return at + " must be an object"
	}

	properties := asMap(schema["properties"])

	for _, name := range asSlice(schema["required"]) {
		if _, ok := object[name.(string)]; !ok {
			return fmt.Sprintf("%s.%s is required", at, name)
		}
	}

	for name, field := range object {
		property := asMap(properties[name])
		if property == nil {
			if schema["additionalProperties"] == false {
				return fmt.Sprintf("%s.%s is not in the contract", at, name)
			}

			continue
		}

		if problem := validate(doc, property, field, at+"."+name); problem != "" {
			return problem
		}
	}

	return ""
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)

	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)

	return s
}
