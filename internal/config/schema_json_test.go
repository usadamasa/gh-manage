package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// settings/schema.json はエディタ向けの写しで、正は decodeStrict と validate()。
// ここのテストで両者のずれを検出する。
const (
	schemaPath   = "../../settings/schema.json"
	settingsPath = "../../settings"
)

func readSchemaDoc(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse %s: %v", schemaPath, err)
	}
	m, ok := doc.(map[string]any)
	if !ok {
		t.Fatalf("%s: top level must be an object", schemaPath)
	}
	return m
}

func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", readSchemaDoc(t)); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("schema.json")
	if err != nil {
		t.Fatalf("compile %s: %v", schemaPath, err)
	}
	return sch
}

// yamlToJSON converts a YAML document into the value jsonschema validates. 空の document は null になる。
func yamlToJSON(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSchema_AcceptsSettings(t *testing.T) {
	sch := compileSchema(t)
	overlays, err := filepath.Glob(filepath.Join(settingsPath, "repos", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	paths := append([]string{filepath.Join(settingsPath, "base.yaml")}, overlays...)
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path) // #nosec G304 -- リポジトリの settings を読むテスト
			if err != nil {
				t.Fatal(err)
			}
			if err := sch.Validate(yamlToJSON(t, data)); err != nil {
				t.Errorf("schema rejects %s: %v", path, err)
			}
		})
	}
}

// TestSchema_AgreesWithGo checks the schema and Go on the same base.yaml.
// schema は 1 ファイル単位でしか見られないので、merge 後にしか決まらない検査 (target の必須など) は schema 側で通す。
func TestSchema_AgreesWithGo(t *testing.T) {
	tests := []struct {
		name          string
		base          string
		wantSchemaErr bool
		wantGoErr     bool
	}{
		{name: "testBase", base: testBase},
		{name: "空の document", base: ""},
		{name: "空の map", base: "{}\n"},
		{name: "未知のキー", base: "foo: 1\n", wantSchemaErr: true, wantGoErr: true},
		{name: "repository の未知のキー", base: "repository:\n  name: x\n", wantSchemaErr: true, wantGoErr: true},
		{name: "visibility の enum", base: "repository:\n  visibility: internal\n", wantSchemaErr: true, wantGoErr: true},
		{name: "bool に文字列", base: "repository:\n  has_issues: maybe\n", wantSchemaErr: true, wantGoErr: true},
		// yaml.v3 は bool の field に限って YAML 1.1 の yes / on を受ける。schema は true / false だけを勧める
		{name: "bool に yes", base: "repository:\n  has_issues: \"yes\"\n", wantSchemaErr: true},
		{name: "overlay の null で削除", base: "repository:\n  description: null\nrulesets: null\nsecrets:\n  X: null\n"},
		{name: "managed_topic", base: "managed_topic: gh-managed\n"},
		{name: "managed_topic の空文字", base: "managed_topic: \"\"\n"},
		{name: "managed_topic の pattern", base: "managed_topic: Gh_Managed\n", wantSchemaErr: true, wantGoErr: true},
		{name: "dependabot_runner", base: "dependabot_runner: standard\n"},
		{name: "dependabot_runner の空文字", base: "dependabot_runner: \"\"\n"},
		{name: "dependabot_runner の前後の空白", base: "dependabot_runner: \"standard \"\n", wantSchemaErr: true, wantGoErr: true},
		{name: "topics", base: "topics: [go, cli, gh-manage, 0x]\n"},
		{name: "topics の大文字", base: "topics: [go, Go]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "topics の - 始まり", base: "topics: [-go]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "topics の 51 文字", base: "topics: [" + strings.Repeat("a", 51) + "]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "topics の空文字", base: "topics: [\"\"]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "ruleset の target の enum", base: "rulesets:\n  r:\n    target: foo\n    enforcement: active\n", wantSchemaErr: true, wantGoErr: true},
		{name: "ruleset の enforcement の enum", base: "rulesets:\n  r:\n    target: branch\n    enforcement: on\n", wantSchemaErr: true, wantGoErr: true},
		{name: "ruleset の target 無しは merge 後に決まる", base: "rulesets:\n  r:\n    enforcement: active\n", wantGoErr: true},
		{name: "rule の type 無し", base: "rulesets:\n  r:\n    target: branch\n    enforcement: active\n    rules:\n      - parameters: {}\n", wantSchemaErr: true, wantGoErr: true},
		{name: "rule の parameters は自由", base: "rulesets:\n  r:\n    target: branch\n    enforcement: active\n    rules:\n      - type: x\n        parameters:\n          a: [1, null]\n"},
		{name: "actor_id に文字列", base: "rulesets:\n  r:\n    target: branch\n    enforcement: active\n    bypass_actors:\n      - actor_id: abc\n        actor_type: Team\n", wantSchemaErr: true, wantGoErr: true},
		{name: "variable の平文と from_env", base: "variables:\n  A: x\n  B: 1\n  C:\n    from_env: C_ENV\n"},
		{name: "variable の GITHUB_ 接頭辞", base: "variables:\n  github_token: x\n", wantSchemaErr: true, wantGoErr: true},
		{name: "variable の名前が数字で始まる", base: "variables:\n  1A: x\n", wantSchemaErr: true, wantGoErr: true},
		{name: "variable の未知のフィールド", base: "variables:\n  A:\n    value: x\n", wantSchemaErr: true, wantGoErr: true},
		{name: "variable の from_env が空", base: "variables:\n  A:\n    from_env: \"\"\n", wantSchemaErr: true, wantGoErr: true},
		{name: "variable の値が list", base: "variables:\n  A: [x]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "secret の平文", base: "secrets:\n  A: x\n", wantSchemaErr: true, wantGoErr: true},
		{name: "secret の from_env 無し", base: "secrets:\n  A: {}\n", wantSchemaErr: true, wantGoErr: true},
		{name: "secret の from_env の pattern", base: "dependabot_secrets:\n  A:\n    from_env: 1BAD\n", wantSchemaErr: true, wantGoErr: true},
		{name: "secret の GITHUB_ 接頭辞", base: "secrets:\n  GITHUB_X:\n    from_env: X\n", wantSchemaErr: true, wantGoErr: true},
		{name: "labels", base: "prune:\n  labels: false\nlabels:\n  bug:\n    color: d73a4a\n    description: x\n  \"priority: high\":\n    color: \"B60205\"\n  wontfix: null\n"},
		{name: "label の color の # 付き", base: "labels:\n  bug:\n    color: \"#d73a4a\"\n", wantSchemaErr: true, wantGoErr: true},
		{name: "label の color の桁数", base: "labels:\n  bug:\n    color: fff\n", wantSchemaErr: true, wantGoErr: true},
		// yaml.v3 は string の field へ文字列のまま入れるが、schema 側では整数に読まれる。引用符を付けるよう促す
		{name: "label の color が引用符なしの数字", base: "labels:\n  bug:\n    color: 000000\n", wantSchemaErr: true},
		{name: "label の color 無しは merge 後に決まる", base: "labels:\n  bug:\n    description: x\n", wantGoErr: true},
		{name: "label の未知のフィールド", base: "labels:\n  bug:\n    color: d73a4a\n    default: true\n", wantSchemaErr: true, wantGoErr: true},
		{name: "label の名前が空", base: "labels:\n  \"\":\n    color: d73a4a\n", wantSchemaErr: true, wantGoErr: true},
		{name: "data", base: "data:\n  rulesets: [legacy main]\n  variables: [V]\n  secrets: [S]\n  dependabot_secrets: [D]\n  labels: [\"priority: high\"]\n"},
		{name: "data と labels の両方に同じ名前", base: "labels:\n  bug:\n    color: d73a4a\ndata:\n  labels: [bug]\n", wantGoErr: true},
		{name: "data の null で削除", base: "data:\n  secrets: null\n"},
		{name: "data の未知のキー", base: "data:\n  topics: [x]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "data の値が map", base: "data:\n  secrets:\n    S: {}\n", wantSchemaErr: true, wantGoErr: true},
		{name: "data の secret の GITHUB_ 接頭辞", base: "data:\n  secrets: [GITHUB_X]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "data の variable の名前が数字で始まる", base: "data:\n  variables: [1A]\n", wantSchemaErr: true, wantGoErr: true},
		{name: "data の重複", base: "data:\n  secrets: [S, S]\n", wantSchemaErr: true, wantGoErr: true},
		// 別のセクションとの衝突は merge 後にしか決まらない
		{name: "data と secrets の両方に同じ名前", base: "secrets:\n  S:\n    from_env: S\ndata:\n  secrets: [S]\n", wantGoErr: true},
		{name: "data と rulesets の両方に同じ名前", base: "rulesets:\n  r:\n    target: branch\n    enforcement: active\ndata:\n  rulesets: [r]\n", wantGoErr: true},
		{name: "actions_policies", base: "prune:\n  actions_policies: false\nactions_policies:\n  p:\n    enforcement: active\n    conditions:\n      workflow_path:\n        include: [.github/workflows/a.yml]\n        exclude: []\n    rules:\n      - type: restrict_action_events\n        parameters:\n          allowed_events: [pull_request_target]\n"},
		{name: "actions_policy の conditions は省ける", base: "actions_policies:\n  p:\n    enforcement: disabled\n"},
		{name: "actions_policy の enforcement の enum", base: "actions_policies:\n  p:\n    enforcement: on\n", wantSchemaErr: true, wantGoErr: true},
		{name: "actions_policy の enforcement 無しは merge 後に決まる", base: "actions_policies:\n  p:\n    rules: []\n", wantGoErr: true},
		{name: "actions_policy の conditions の未知のキー", base: "actions_policies:\n  p:\n    enforcement: active\n    conditions:\n      ref_name: {}\n", wantSchemaErr: true, wantGoErr: true},
		{name: "actions_policy の rule の type 無し", base: "actions_policies:\n  p:\n    enforcement: active\n    rules:\n      - parameters: {}\n", wantSchemaErr: true, wantGoErr: true},
		{name: "actions_policy の名前が空", base: "actions_policies:\n  \"\":\n    enforcement: active\n", wantSchemaErr: true, wantGoErr: true},
		{name: "data の actions_policies", base: "data:\n  actions_policies: [legacy]\n"},
		{name: "security", base: `security:
  secret_scanning: true
  secret_scanning_push_protection: true
  private_vulnerability_reporting: true
  dependabot_alerts: true
  dependabot_security_updates: false
  codeql_default_setup: null
`},
		{name: "security の null で削除", base: "security: null\n"},
		{name: "security の未知のキー", base: `security:
  advanced_security: true
`, wantSchemaErr: true, wantGoErr: true},
		{name: "security の値が bool でない", base: `security:
  secret_scanning: enabled
`, wantSchemaErr: true, wantGoErr: true},
		// visibility は base と overlay を merge した結果で決まる
		{name: "private の security", base: `repository:
  visibility: private
security:
  secret_scanning: true
`, wantGoErr: true},
		{name: "data と actions_policies の両方に同じ名前", base: "actions_policies:\n  p:\n    enforcement: active\ndata:\n  actions_policies: [p]\n", wantGoErr: true},
	}
	sch := compileSchema(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schemaErr := sch.Validate(yamlToJSON(t, []byte(tt.base)))
			if (schemaErr != nil) != tt.wantSchemaErr {
				t.Errorf("schema: error = %v, wantErr %v", schemaErr, tt.wantSchemaErr)
			}

			dir := writeSettings(t, tt.base, map[string]string{"r": "{}\n"})
			cfg, goErr := Load(dir)
			if goErr == nil {
				_, goErr = cfg.Render("r")
			}
			if (goErr != nil) != tt.wantGoErr {
				t.Errorf("go: error = %v, wantErr %v", goErr, tt.wantGoErr)
			}
		})
	}
}

// lookup follows a JSON pointer such as "/definitions/ruleset" from the schema root.
func lookup(t *testing.T, doc map[string]any, pointer string) map[string]any {
	t.Helper()
	cur := doc
	for key := range strings.SplitSeq(strings.TrimPrefix(pointer, "/"), "/") {
		if key == "" {
			continue
		}
		next, ok := cur[key].(map[string]any)
		if !ok {
			t.Fatalf("schema has no object at %s (missing %q)", pointer, key)
		}
		cur = next
	}
	return cur
}

func TestSchema_PropertiesMatchStructs(t *testing.T) {
	tests := []struct {
		typ     reflect.Type
		pointer string
	}{
		{reflect.TypeFor[Settings](), "/"},
		{reflect.TypeFor[Prune](), "/definitions/prune"},
		{reflect.TypeFor[Data](), "/definitions/data"},
		{reflect.TypeFor[Repository](), "/definitions/repository"},
		{reflect.TypeFor[Security](), "/definitions/security"},
		{reflect.TypeFor[Ruleset](), "/definitions/ruleset"},
		{reflect.TypeFor[BypassActor](), "/definitions/bypass_actor"},
		{reflect.TypeFor[Conditions](), "/definitions/conditions"},
		{reflect.TypeFor[RefName](), "/definitions/ref_name"},
		{reflect.TypeFor[Rule](), "/definitions/rule"},
		{reflect.TypeFor[ActionsPolicy](), "/definitions/actions_policy"},
		{reflect.TypeFor[ActionsPolicyConditions](), "/definitions/actions_policy_conditions"},
		{reflect.TypeFor[WorkflowPath](), "/definitions/workflow_path"},
		{reflect.TypeFor[Secret](), "/definitions/secret"},
	}
	doc := readSchemaDoc(t)
	for _, tt := range tests {
		t.Run(tt.typ.Name(), func(t *testing.T) {
			var want []string
			for f := range tt.typ.Fields() {
				want = append(want, strings.Split(f.Tag.Get("yaml"), ",")[0])
			}
			obj := lookup(t, doc, tt.pointer)
			props, _ := obj["properties"].(map[string]any)
			var got []string
			for k := range props {
				got = append(got, k)
			}
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s properties = %v, want %v (yaml tags of %s)", tt.pointer, got, want, tt.typ)
			}
			if obj["additionalProperties"] != false {
				t.Errorf("%s: additionalProperties must be false (decodeStrict rejects unknown keys)", tt.pointer)
			}
		})
	}
}

func TestSchema_EnumsMatchGo(t *testing.T) {
	tests := []struct {
		pointer string
		want    []string
	}{
		{"/definitions/repository/properties/visibility", visibilities},
		{"/definitions/ruleset/properties/target", rulesetTargets},
		{"/definitions/ruleset/properties/enforcement", rulesetEnforcemts},
		{"/definitions/actions_policy/properties/enforcement", actionsPolicyEnforcements},
	}
	doc := readSchemaDoc(t)
	for _, tt := range tests {
		t.Run(tt.pointer, func(t *testing.T) {
			raw, _ := lookup(t, doc, tt.pointer)["enum"].([]any)
			var got []string
			for _, v := range raw {
				if s, ok := v.(string); ok {
					got = append(got, s)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s enum = %v, want %v", tt.pointer, got, tt.want)
			}
		})
	}
}

func TestSchema_PatternsMatchGo(t *testing.T) {
	tests := []struct {
		pointer string
		want    string
	}{
		{"/definitions/env_name", envNamePattern.String()},
		{"/definitions/topic", topicPattern.String()},
	}
	doc := readSchemaDoc(t)
	for _, tt := range tests {
		t.Run(tt.pointer, func(t *testing.T) {
			if got := lookup(t, doc, tt.pointer)["pattern"]; got != tt.want {
				t.Errorf("%s pattern = %v, want %q", tt.pointer, got, tt.want)
			}
		})
	}
}
