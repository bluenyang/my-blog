package api

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// field는 모델과 계약을 같은 모양으로 맞춰 비교하기 위한 것이다. 이를테면 "string", "integer>=1", "PublicImage".
type field struct {
	kind     string
	required bool
	list     bool
}

// shapes는 항목 이름마다 물려받은 것까지 펼친 필드다.
type shapes map[string]map[string]field

var (
	comments   = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	docBlock   = regexp.MustCompile(`\{\s*doc\s*\}`)
	definition = regexp.MustCompile(`(?:item|enum|attribute) def (\w+)(?:\s*:>\s*(\w+))?\s*(?:\{([^{}]*)\}|;)`)
	member     = regexp.MustCompile(`^(?:ref )?(?:attribute|item) (\w+) : (\w+)(?: \[(.+?)\])?( ordered)?$`)
	literal    = regexp.MustCompile(`^enum (\w+)$`)
)

var scalars = map[string]string{
	"String": "string", "Boolean": "boolean", "Timestamp": "string date-time",
	"Natural": "integer>=0", "Positive": "integer>=1",
}

// modelShapes는 root에서 닿는 항목만 읽는다. 모르는 표기가 나오면 비교에서 빠뜨리지 않고 실패한다.
func modelShapes(source, root string) (shapes, error) {
	source = docBlock.ReplaceAllString(comments.ReplaceAllString(source, ""), ";")
	definitions := map[string][]string{}
	for _, m := range definition.FindAllStringSubmatch(source, -1) {
		definitions[m[1]] = []string{m[2], m[3]}
	}
	result := shapes{}
	var visit func(name string) (string, error)
	visit = func(name string) (string, error) {
		if kind, ok := scalars[name]; ok {
			return kind, nil
		}
		if _, ok := result[name]; ok {
			return name, nil
		}
		def, ok := definitions[name]
		if !ok {
			return "", fmt.Errorf("model has no readable definition of %s", name)
		}
		parent, body := def[0], strings.Join(strings.Fields(def[1]), " ")
		fields, values := map[string]field{}, []string{}
		if body == "" && parent != "" {
			return visit(parent)
		}
		result[name] = fields
		if parent != "" {
			if _, err := visit(parent); err != nil {
				return "", err
			}
			maps.Copy(fields, result[parent])
		}
		for line := range strings.SplitSeq(body, ";") {
			// 주석을 지우면 항목의 설명은 doc만 남는다
			line = strings.TrimPrefix(strings.TrimSpace(line), "doc ")
			if line == "" {
				continue
			}
			if m := literal.FindStringSubmatch(line); m != nil {
				values = append(values, m[1])
				continue
			}
			m := member.FindStringSubmatch(line)
			if m == nil {
				return "", fmt.Errorf("%s: cannot read %q", name, line)
			}
			kind, err := visit(m[2])
			if err != nil {
				return "", err
			}
			f := field{kind: kind}
			switch m[3] {
			case "", "1":
				f.required = true
			case "0..1":
			case "0..*":
				// 목록은 비어 있어도 배열로 준다
				f.required, f.list = true, true
			default:
				return "", fmt.Errorf("%s.%s: unknown multiplicity %q", name, m[1], m[3])
			}
			fields[m[1]] = f
		}
		if len(values) > 0 {
			delete(result, name)
			return enumKind(values), nil
		}
		return name, nil
	}
	_, err := visit(root)
	return result, err
}

func enumKind(values []string) string {
	return "enum " + strings.Join(slices.Sorted(slices.Values(values)), "|")
}

type schema struct {
	Ref        string            `yaml:"$ref"`
	Type       string            `yaml:"type"`
	Format     string            `yaml:"format"`
	Minimum    *int              `yaml:"minimum"`
	Enum       []string          `yaml:"enum"`
	Required   []string          `yaml:"required"`
	Properties map[string]schema `yaml:"properties"`
	Items      *schema           `yaml:"items"`
	AllOf      []schema          `yaml:"allOf"`
}

func contractShapes(source, root string) (shapes, error) {
	var doc struct {
		Components struct{ Schemas map[string]schema }
	}
	if err := yaml.Unmarshal([]byte(source), &doc); err != nil {
		return nil, err
	}
	const prefix = "#/components/schemas/"
	result := shapes{}
	var visit func(name string) error
	// flatten은 allOf를 따라가며 s의 필드를 fields에 더한다
	var flatten func(s schema, fields map[string]field) error
	flatten = func(s schema, fields map[string]field) error {
		if s.Ref != "" {
			return flatten(doc.Components.Schemas[strings.TrimPrefix(s.Ref, prefix)], fields)
		}
		for _, part := range s.AllOf {
			if err := flatten(part, fields); err != nil {
				return err
			}
		}
		for name, p := range s.Properties {
			var f field
			if p.Type == "array" && p.Items != nil {
				f.list, p = true, *p.Items
			}
			switch {
			case p.Ref != "":
				f.kind = strings.TrimPrefix(p.Ref, prefix)
				if err := visit(f.kind); err != nil {
					return err
				}
			case len(p.Enum) > 0:
				f.kind = enumKind(p.Enum)
			case p.Type == "integer" && p.Minimum != nil:
				f.kind = fmt.Sprintf("integer>=%d", *p.Minimum)
			case p.Type == "string" && p.Format != "":
				f.kind = "string " + p.Format
			default:
				f.kind = p.Type
			}
			fields[name] = f
		}
		for _, name := range s.Required {
			f, ok := fields[name]
			if !ok {
				return fmt.Errorf("required field %q has no schema", name)
			}
			f.required = true
			fields[name] = f
		}
		return nil
	}
	visit = func(name string) error {
		if _, ok := result[name]; ok {
			return nil
		}
		s, ok := doc.Components.Schemas[name]
		if !ok {
			return fmt.Errorf("contract has no schema %s", name)
		}
		result[name] = map[string]field{}
		return flatten(s, result[name])
	}
	return result, visit(root)
}

// differences는 계약에만 있는 필드와 모델에만 있는 필드, 모양이 다른 필드를 모두 모은다.
func differences(model, contract string) ([]string, error) {
	want, err := modelShapes(model, "SiteSnapshot")
	if err != nil {
		return nil, err
	}
	got, err := contractShapes(contract, "SiteSnapshot")
	if err != nil {
		return nil, err
	}
	// 부모는 필드를 물려준 뒤에는 따로 비교할 것이 없다. 응답에 나오는 항목만 남긴다
	for _, base := range []string{"ReadResponse", "SiteResponse"} {
		delete(want, base)
	}
	var diffs []string
	for _, name := range slices.Sorted(maps.Keys(merge(want, got))) {
		for _, key := range slices.Sorted(maps.Keys(merge(want[name], got[name]))) {
			w, inModel := want[name][key]
			g, inContract := got[name][key]
			if w != g || inModel != inContract {
				diffs = append(diffs, fmt.Sprintf("%s.%s: model %+v (%v), contract %+v (%v)", name, key, w, inModel, g, inContract))
			}
		}
	}
	return diffs, nil
}

func merge[V any](a, b map[string]V) map[string]V {
	all := maps.Clone(a)
	if all == nil {
		all = map[string]V{}
	}
	maps.Copy(all, b)
	return all
}

func sources(t *testing.T) (model, contract string) {
	t.Helper()
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const dir = "../../../docs/model/"
	return read(dir+"content.sysml") + read(dir+"interfaces.sysml"), read("openapi.yaml")
}

func TestContractMatchesModel(t *testing.T) {
	model, contract := sources(t)
	diffs, err := differences(model, contract)
	if err != nil {
		t.Fatal(err)
	}
	for _, diff := range diffs {
		t.Error(diff)
	}
	// 읽지 못한 것이 많으면 비교할 것이 없어서 통과한다
	read, err := modelShapes(model, "SiteSnapshot")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"PostDetail", "PostSummary", "PublicAuthor", "PublicBlog", "PublicCategory", "PublicImage", "PublicLicense", "PublicLink", "PublicSeries", "PublicTag", "SiteSnapshot", "TocEntry"} {
		if len(read[name]) == 0 {
			t.Errorf("no fields read for %s", name)
		}
	}
}

// 한쪽만 바뀌면 비교가 알아챈다.
func TestContractDriftIsFound(t *testing.T) {
	model, contract := sources(t)
	for _, tt := range []struct {
		name            string
		inModel         bool
		old, new, found string
	}{
		{"모델에만 있는 필드", true, "attribute anchor : String;", "attribute anchor : String; attribute id : String;", "TocEntry.id"},
		{"모델의 필드 이름", true, "item blogInfo :", "item blog :", "SiteSnapshot.blogInfo"},
		{"모델의 선택 필드", true, "attribute commercialUse : Boolean;\n    attribute changePolicy : ChangePolicy;\n    attribute note", "attribute commercialUse : Boolean [0..1];\n    attribute changePolicy : ChangePolicy;\n    attribute note", "PublicLicense.commercialUse"},
		{"모델의 타입", true, "attribute nickname : String;\n    attribute avatarUrl", "attribute nickname : Natural;\n    attribute avatarUrl", "PublicAuthor.nickname"},
		{"모델의 열거 값", true, "enum noDerivative;", "enum noDerivative; enum none;", "PublicLicense.changePolicy"},
		{"모델의 목록", true, "item navigation : PublicLink [0..*] ordered;", "item navigation : PublicLink [0..1];", "SiteSnapshot.navigation"},
		{"계약에만 있는 필드", false, "anchor: { type: string,", "id: { type: string }\n        anchor: { type: string,", "TocEntry.id"},
		{"계약의 필수 목록", false, "required: [nickname]", "required: [nickname, avatarUrl]", "PublicAuthor.avatarUrl"},
		{"물려받은 필드의 필수 목록", false, "required: [outcome]", "required: []", "SiteSnapshot.outcome"},
		{"계약의 열거 값", false, "enum: [ok, moved, notFound, gone]", "enum: [ok, moved, notFound]", "SiteSnapshot.outcome"},
		{"계약의 최솟값", false, "level: { type: integer, minimum: 1,", "level: { type: integer, minimum: 0,", "TocEntry.level"},
		{"계약의 참조", false, "items: { $ref: '#/components/schemas/TocEntry' }", "items: { $ref: '#/components/schemas/PublicTag' }", "PostDetail.toc"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, c := model, contract
			source := &c
			if tt.inModel {
				source = &m
			}
			if strings.Count(*source, tt.old) != 1 {
				t.Fatalf("%q is not unique in the source", tt.old)
			}
			*source = strings.Replace(*source, tt.old, tt.new, 1)
			diffs, err := differences(m, c)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(diffs, func(diff string) bool { return strings.HasPrefix(diff, tt.found+":") }) {
				t.Errorf("%s was not reported: %q", tt.found, diffs)
			}
		})
	}
}
