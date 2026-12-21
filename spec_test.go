package oz

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Each wire type is checked against its schema in openapi/v1.json: the Go
// struct has exactly the schema's properties, required properties are never
// omitempty, and optional ones always are. Nested objects are checked too.
// This covers the bodies that have no fixture, such as DeviceConfig.

type schema struct {
	Ref                  string             `json:"$ref"`
	Type                 string             `json:"type"`
	Properties           map[string]*schema `json:"properties"`
	Required             []string           `json:"required"`
	Items                *schema            `json:"items"`
	AnyOf                []*schema          `json:"anyOf"`
	AdditionalProperties json.RawMessage    `json:"additionalProperties"`
	ContentSchema        *schema            `json:"contentSchema"`
	Enum                 []any              `json:"enum"`
}

type spec struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]*schema `json:"schemas"`
	} `json:"components"`
}

func loadSpec(t *testing.T) spec {
	t.Helper()
	raw, err := os.ReadFile("openapi/v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var s spec
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s spec) resolve(t *testing.T, sc *schema) *schema {
	t.Helper()
	for sc != nil && sc.Ref != "" {
		name := strings.TrimPrefix(sc.Ref, "#/components/schemas/")
		next, ok := s.Components.Schemas[name]
		if !ok {
			t.Fatalf("unresolved %s", sc.Ref)
		}
		sc = next
	}
	return sc
}

// object folds a schema into one object shape: a union of object variants
// (CaptureStart) has every variant's properties, and a property is required
// only when every variant requires it. Nullable unions drop the null.
func (s spec) object(t *testing.T, sc *schema) (props map[string]*schema, required []string, ok bool) {
	sc = s.resolve(t, sc)
	if sc == nil {
		return nil, nil, false
	}
	if sc.ContentSchema != nil {
		return s.object(t, sc.ContentSchema)
	}
	if sc.Properties != nil {
		return sc.Properties, sc.Required, true
	}
	if len(sc.AnyOf) == 0 {
		return nil, nil, false
	}
	props = map[string]*schema{}
	first := true
	for _, v := range sc.AnyOf {
		p, r, isObj := s.object(t, v)
		if !isObj {
			continue
		}
		for k, ps := range p {
			props[k] = ps
		}
		if first {
			required = slices.Clone(r)
			first = false
		} else {
			required = slices.DeleteFunc(required, func(k string) bool { return !slices.Contains(r, k) })
		}
	}
	return props, required, len(props) > 0
}

func (s spec) items(t *testing.T, sc *schema) *schema {
	sc = s.resolve(t, sc)
	if sc == nil {
		return nil
	}
	if sc.Items != nil {
		return sc.Items
	}
	for _, v := range sc.AnyOf {
		if it := s.items(t, v); it != nil {
			return it
		}
	}
	return nil
}

func (s spec) check(t *testing.T, where string, rt reflect.Type, sc *schema) {
	t.Helper()
	for rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}
	switch rt.Kind() {
	case reflect.Slice:
		it := s.items(t, sc)
		if it == nil {
			t.Errorf("%s: Go has a slice, schema has no items", where)
			return
		}
		s.check(t, where+"[]", rt.Elem(), it)
		return
	case reflect.Struct:
	default:
		return
	}
	props, required, ok := s.object(t, sc)
	if !ok {
		t.Errorf("%s: Go has struct %s, schema is not an object", where, rt.Name())
		return
	}
	seen := map[string]bool{}
	for i := range rt.NumField() {
		f := rt.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		seen[name] = true
		ps, inSpec := props[name]
		if !inSpec {
			t.Errorf("%s.%s: schema has no property %q", where, f.Name, name)
			continue
		}
		omit := strings.Contains(opts, "omitempty")
		if req := slices.Contains(required, name); req && omit {
			t.Errorf("%s.%s: %q is required but omitempty", where, f.Name, name)
		} else if !req && !omit {
			t.Errorf("%s.%s: %q is optional but always sent", where, f.Name, name)
		}
		s.check(t, where+"."+name, f.Type, ps)
	}
	for name := range props {
		if !seen[name] {
			t.Errorf("%s: Go struct %s has no field for %q", where, rt.Name(), name)
		}
	}
}

func TestTypesMatchSpec(t *testing.T) {
	s := loadSpec(t)
	cases := []struct {
		schema string
		target any
	}{
		{"AudioMeta", AudioMeta{}},
		{"AudioUploaded", AudioUploaded{}},
		{"TranscriptsPayload", Transcripts{}},
		{"TranscriptsAccepted", TranscriptsAccepted{}},
		{"HeartbeatPayload", Heartbeat{}},
		{"HeartbeatAccepted", HeartbeatAccepted{}},
		{"DeviceConfig", DeviceConfig{}},
	}
	for _, tc := range cases {
		sc, ok := s.Components.Schemas[tc.schema]
		if !ok {
			t.Errorf("spec has no schema %s", tc.schema)
			continue
		}
		s.check(t, tc.schema, reflect.TypeOf(tc.target), sc)
	}
}

// The client calls these routes and no others.
func TestRoutesAreInSpec(t *testing.T) {
	s := loadSpec(t)
	for _, r := range []struct{ method, path string }{
		{"post", "/v1/audio"},
		{"post", "/v1/transcripts"},
		{"put", "/v1/device/heartbeat"},
		{"get", "/v1/device/config"},
	} {
		if _, ok := s.Paths[r.path][r.method]; !ok {
			t.Errorf("spec has no %s %s", r.method, r.path)
		}
	}
}

func TestProblemCodesMatchSpec(t *testing.T) {
	s := loadSpec(t)
	ours := []string{
		CodeInvalidRequest, CodeUnauthorized, CodeForbidden, CodeNotFound,
		CodeConflict, CodePayloadTooLarge, CodeUnsupportedMediaType,
		CodeUpgradeRequired, CodeRateLimited, CodeInternal, CodeBadGateway,
		CodeUnavailable,
	}
	var theirs []string
	for name, sc := range s.Components.Schemas {
		if !strings.HasSuffix(name, "ProblemEncoded") {
			continue
		}
		code := sc.Properties["code"]
		if code == nil || len(code.Enum) != 1 {
			t.Fatalf("%s: want one code enum value", name)
		}
		v, ok := code.Enum[0].(string)
		if !ok {
			t.Fatalf("%s: code enum is not a string", name)
		}
		theirs = append(theirs, v)
	}
	slices.Sort(ours)
	slices.Sort(theirs)
	if !slices.Equal(ours, theirs) {
		t.Fatalf("problem codes drifted\n ours %v\nspec %v", ours, theirs)
	}
}

// problem decodes every problem body, so it has each property that any
// problem schema has, and no others.
func TestProblemFieldsMatchSpec(t *testing.T) {
	s := loadSpec(t)
	theirs := map[string]bool{}
	for name, sc := range s.Components.Schemas {
		if !strings.HasSuffix(name, "ProblemEncoded") {
			continue
		}
		for k := range sc.Properties {
			theirs[k] = true
		}
	}
	ours := map[string]bool{}
	rt := reflect.TypeOf(problem{})
	for i := range rt.NumField() {
		name, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
		ours[name] = true
	}
	if !maps.Equal(ours, theirs) {
		t.Fatalf("problem fields drifted\n ours %v\nspec %v", slices.Sorted(maps.Keys(ours)), slices.Sorted(maps.Keys(theirs)))
	}
}

// FieldError is one item of invalid_request's errors, and a path segment is
// a key or an index.
func TestFieldErrorMatchesSpec(t *testing.T) {
	s := loadSpec(t)
	ir := s.Components.Schemas["InvalidRequestProblemEncoded"]
	if ir == nil || ir.Properties["errors"] == nil {
		t.Fatal("spec has no invalid_request errors")
	}
	props, required, ok := s.object(t, s.items(t, ir.Properties["errors"]))
	if !ok {
		t.Fatal("errors items are not objects")
	}
	if got := slices.Sorted(maps.Keys(props)); !slices.Equal(got, []string{"path"}) || !slices.Equal(required, []string{"path"}) {
		t.Fatalf("errors item has properties %v, required %v; FieldError has only a required path", got, required)
	}
	f, _ := reflect.TypeOf(FieldError{}).FieldByName("Path")
	if tag := f.Tag.Get("json"); tag != "path" {
		t.Fatalf("FieldError.Path tag = %q, want required \"path\"", tag)
	}
	var kinds []string
	for _, v := range s.items(t, props["path"]).AnyOf {
		kinds = append(kinds, s.resolve(t, v).Type)
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{"integer", "string"}) {
		t.Fatalf("path segment kinds = %v, want integer and string", kinds)
	}
}
