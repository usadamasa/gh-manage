package config

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Settings is the desired state of one repository: base.yaml merged with repos/<name>.yaml.
type Settings struct {
	Prune Prune `yaml:"prune"`
	Data  Data  `yaml:"data,omitempty"`
	// ManagedTopic is a topic every managed repository carries so that they can be told apart on GitHub.
	// plan が desired の topics に足す (topics を宣言していなければ live の topics に足す)。render には出ない。
	ManagedTopic string     `yaml:"managed_topic,omitempty"`
	Repository   Repository `yaml:"repository,omitempty"`
	Topics       []string   `yaml:"topics,omitempty"`
	Security     Security   `yaml:"security,omitempty"`
	// DependabotRunner は Dependabot のジョブを動かす runner。DependabotRunnerStandard か、runner のラベル 1 つ。
	// 空は「宣言していない」を表し、plan で比べない。
	DependabotRunner string             `yaml:"dependabot_runner,omitempty"`
	Rulesets         map[string]Ruleset `yaml:"rulesets,omitempty"`
	// ActionsPolicies は repository の Actions policy (workflow execution protections)。キーが policy の名前。
	ActionsPolicies   map[string]ActionsPolicy `yaml:"actions_policies,omitempty"`
	Variables         Variables                `yaml:"variables,omitempty"`
	Secrets           Secrets                  `yaml:"secrets,omitempty"`
	DependabotSecrets Secrets                  `yaml:"dependabot_secrets,omitempty"`
	// Labels は nil (キーを書いていない) なら plan で比べない。既定ラベルの notice を全リポジトリに出さないため。
	Labels map[string]Label `yaml:"labels,omitempty"`
}

// DependabotRunnerStandard is the DependabotRunner of repositories that use the standard GitHub-hosted runners.
const DependabotRunnerStandard = "standard"

// Prune decides, per kind, whether resources that are not declared are deleted. Default false.
type Prune struct {
	Rulesets          bool `yaml:"rulesets"`
	ActionsPolicies   bool `yaml:"actions_policies"`
	Variables         bool `yaml:"variables"`
	Secrets           bool `yaml:"secrets"`
	DependabotSecrets bool `yaml:"dependabot_secrets"`
	Labels            bool `yaml:"labels"`
}

// Data lists, per kind, resources that gh-manage does not manage but expects to exist.
// Terraform の data source と同じく作らず消さず (prune でも消さない)、live に無ければ plan をエラーにする。
type Data struct {
	Rulesets          []string `yaml:"rulesets,omitempty"`
	ActionsPolicies   []string `yaml:"actions_policies,omitempty"`
	Variables         []string `yaml:"variables,omitempty"`
	Secrets           []string `yaml:"secrets,omitempty"`
	DependabotSecrets []string `yaml:"dependabot_secrets,omitempty"`
	Labels            []string `yaml:"labels,omitempty"`
}

// Label is an issue label. The map key in Settings.Labels is its name.
// description を省くと空とみなし、color と description は常に比べる。
type Label struct {
	Color       string `yaml:"color" json:"color"`
	Description string `yaml:"description,omitempty" json:"description"`
}

// Repository holds the fields of PATCH /repos/{owner}/{repo}.
// nil は「宣言していない」を表し、plan で比較しない。
// name は rename を防ぐため受け付けない。
type Repository struct {
	Description              *string `yaml:"description,omitempty" json:"description,omitempty"`
	Homepage                 *string `yaml:"homepage,omitempty" json:"homepage,omitempty"`
	Visibility               *string `yaml:"visibility,omitempty" json:"visibility,omitempty"`
	HasIssues                *bool   `yaml:"has_issues,omitempty" json:"has_issues,omitempty"`
	HasProjects              *bool   `yaml:"has_projects,omitempty" json:"has_projects,omitempty"`
	HasWiki                  *bool   `yaml:"has_wiki,omitempty" json:"has_wiki,omitempty"`
	HasDiscussions           *bool   `yaml:"has_discussions,omitempty" json:"has_discussions,omitempty"`
	IsTemplate               *bool   `yaml:"is_template,omitempty" json:"is_template,omitempty"`
	DefaultBranch            *string `yaml:"default_branch,omitempty" json:"default_branch,omitempty"`
	AllowSquashMerge         *bool   `yaml:"allow_squash_merge,omitempty" json:"allow_squash_merge,omitempty"`
	AllowMergeCommit         *bool   `yaml:"allow_merge_commit,omitempty" json:"allow_merge_commit,omitempty"`
	AllowRebaseMerge         *bool   `yaml:"allow_rebase_merge,omitempty" json:"allow_rebase_merge,omitempty"`
	AllowAutoMerge           *bool   `yaml:"allow_auto_merge,omitempty" json:"allow_auto_merge,omitempty"`
	DeleteBranchOnMerge      *bool   `yaml:"delete_branch_on_merge,omitempty" json:"delete_branch_on_merge,omitempty"`
	AllowUpdateBranch        *bool   `yaml:"allow_update_branch,omitempty" json:"allow_update_branch,omitempty"`
	AllowForking             *bool   `yaml:"allow_forking,omitempty" json:"allow_forking,omitempty"`
	WebCommitSignoffRequired *bool   `yaml:"web_commit_signoff_required,omitempty" json:"web_commit_signoff_required,omitempty"`
	SquashMergeCommitTitle   *string `yaml:"squash_merge_commit_title,omitempty" json:"squash_merge_commit_title,omitempty"`
	SquashMergeCommitMessage *string `yaml:"squash_merge_commit_message,omitempty" json:"squash_merge_commit_message,omitempty"`
	MergeCommitTitle         *string `yaml:"merge_commit_title,omitempty" json:"merge_commit_title,omitempty"`
	MergeCommitMessage       *string `yaml:"merge_commit_message,omitempty" json:"merge_commit_message,omitempty"`
}

// Security holds the security features of a repository. true は有効、false は無効。
// desired の nil は「宣言していない」、live の nil は「このリポジトリでは使えない」を表す。
type Security struct {
	SecretScanning                *bool `yaml:"secret_scanning,omitempty" json:"secret_scanning,omitempty"`
	SecretScanningPushProtection  *bool `yaml:"secret_scanning_push_protection,omitempty" json:"secret_scanning_push_protection,omitempty"`
	PrivateVulnerabilityReporting *bool `yaml:"private_vulnerability_reporting,omitempty" json:"private_vulnerability_reporting,omitempty"`
	DependabotAlerts              *bool `yaml:"dependabot_alerts,omitempty" json:"dependabot_alerts,omitempty"`
	DependabotSecurityUpdates     *bool `yaml:"dependabot_security_updates,omitempty" json:"dependabot_security_updates,omitempty"`
	// CodeQLDefaultSetup は有効か無効かだけを持つ。言語は GitHub の自動検出に任せる。
	CodeQLDefaultSetup *bool `yaml:"codeql_default_setup,omitempty" json:"codeql_default_setup,omitempty"`
}

// Ruleset is a repository ruleset. The map key in Settings.Rulesets is its name.
type Ruleset struct {
	Target       string       `yaml:"target" json:"target"`
	Enforcement  string       `yaml:"enforcement" json:"enforcement"`
	BypassActors BypassActors `yaml:"bypass_actors,omitempty" json:"bypass_actors,omitzero"`
	Conditions   *Conditions  `yaml:"conditions,omitempty" json:"conditions,omitempty"`
	Rules        []Rule       `yaml:"rules,omitempty" json:"rules,omitempty"`
}

// BypassActors is the bypass_actors list of a ruleset.
// nil は「宣言していない」、空の list は「bypass を持たない」を表す。
type BypassActors []BypassActor

// IsZero reports whether the list is undeclared. yaml の omitempty と json の omitzero が空の list を残すために見る。
func (b BypassActors) IsZero() bool {
	return b == nil
}

// BypassActor is an entry of bypass_actors in the rulesets API.
type BypassActor struct {
	ActorID    *int64 `yaml:"actor_id,omitempty" json:"actor_id,omitempty"`
	ActorType  string `yaml:"actor_type" json:"actor_type"`
	BypassMode string `yaml:"bypass_mode,omitempty" json:"bypass_mode,omitempty"`
}

// Conditions is the conditions object of the rulesets API.
type Conditions struct {
	RefName *RefName `yaml:"ref_name,omitempty" json:"ref_name,omitempty"`
}

// RefName is conditions.ref_name of the rulesets API.
type RefName struct {
	Include []string `yaml:"include" json:"include"`
	Exclude []string `yaml:"exclude" json:"exclude"`
}

// Rule is an entry of rules[] in the rulesets API. parameters はそのまま API に渡す。
type Rule struct {
	Type       string         `yaml:"type" json:"type"`
	Parameters map[string]any `yaml:"parameters,omitempty" json:"parameters,omitempty"`
}

// ActionsPolicy is a repository Actions policy. The map key in Settings.ActionsPolicies is its name.
// restrict_action_events の allowed_events は許すイベントの allowlist で、書かないイベントは止まる。
type ActionsPolicy struct {
	Enforcement string                   `yaml:"enforcement" json:"enforcement"`
	Conditions  *ActionsPolicyConditions `yaml:"conditions,omitempty" json:"conditions,omitempty"`
	Rules       []Rule                   `yaml:"rules,omitempty" json:"rules,omitempty"`
}

// ActionsPolicyConditions is the conditions object of a repository Actions policy.
// 省くと全 workflow が対象になる。
type ActionsPolicyConditions struct {
	WorkflowPath *WorkflowPath `yaml:"workflow_path,omitempty" json:"workflow_path,omitempty"`
}

// WorkflowPath is conditions.workflow_path of the Actions policies API (workflow のパスか glob)。
type WorkflowPath struct {
	Include []string `yaml:"include" json:"include"`
	Exclude []string `yaml:"exclude" json:"exclude"`
}

// Variable is an Actions variable. 値は平文 (Value) か、plan / apply のときに環境変数から読む (FromEnv)。
type Variable struct {
	Value   string
	FromEnv string
}

// Variables maps a variable name to its value.
type Variables map[string]Variable

// UnmarshalYAML accepts `NAME: value` or `NAME: {from_env: ENV}` (or `NAME: null` in an overlay).
func (vars *Variables) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: variables must be a map", node.Line)
	}
	out := make(Variables, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, val := node.Content[i], node.Content[i+1]
		if val.ShortTag() == "!!null" {
			continue
		}
		v, err := decodeVariable(key.Value, val)
		if err != nil {
			return err
		}
		out[key.Value] = v
	}
	*vars = out
	return nil
}

func decodeVariable(name string, val *yaml.Node) (Variable, error) {
	switch val.Kind {
	case yaml.ScalarNode:
		return Variable{Value: val.Value}, nil
	case yaml.MappingNode:
		var v Variable
		for i := 0; i+1 < len(val.Content); i += 2 {
			k, fv := val.Content[i], val.Content[i+1]
			if k.Value != "from_env" {
				return Variable{}, fmt.Errorf("line %d: variable %s: field %s は使えない。値か `from_env` を書く", k.Line, name, k.Value)
			}
			v.FromEnv = fv.Value
		}
		if v.FromEnv == "" {
			return Variable{}, fmt.Errorf("line %d: variable %s: from_env が空", val.Line, name)
		}
		return v, nil
	default:
		return Variable{}, fmt.Errorf("line %d: variable %s: 値か `from_env: <環境変数名>` で書く", val.Line, name)
	}
}

// MarshalYAML writes a plain value as a scalar and from_env as a map.
func (v Variable) MarshalYAML() (any, error) {
	if v.FromEnv != "" {
		return map[string]string{"from_env": v.FromEnv}, nil
	}
	return v.Value, nil
}

// ResolveEnv fills Value of every from_env variable with lookup(FromEnv).
// 無い (空も含む) ものがあれば、全部を挙げてエラーにする。
func (vars Variables) ResolveEnv(lookup func(string) (string, bool)) error {
	var errs []error
	for _, name := range sortedKeys(vars) {
		v := vars[name]
		if v.FromEnv == "" {
			continue
		}
		if value, ok := lookup(v.FromEnv); ok && value != "" {
			v.Value = value
			vars[name] = v
			continue
		}
		errs = append(errs, fmt.Errorf("variable %s の環境変数 %s が無い", name, v.FromEnv))
	}
	return errors.Join(errs...)
}

// Secret is a secret whose value is read from an environment variable at apply time.
type Secret struct {
	FromEnv string `yaml:"from_env"`
}

// Secrets maps a secret name to where its value comes from.
// 平文の値を YAML に書けないよう、from_env だけを受け付ける。
type Secrets map[string]Secret

// UnmarshalYAML accepts only `NAME: {from_env: ENV}` (or `NAME: null` in an overlay).
func (s *Secrets) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: secrets must be a map", node.Line)
	}
	out := make(Secrets, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, val := node.Content[i], node.Content[i+1]
		if val.ShortTag() == "!!null" {
			continue
		}
		secret, err := decodeSecret(key.Value, val)
		if err != nil {
			return err
		}
		out[key.Value] = secret
	}
	*s = out
	return nil
}

func decodeSecret(name string, val *yaml.Node) (Secret, error) {
	if val.Kind != yaml.MappingNode {
		return Secret{}, fmt.Errorf("line %d: secret %s: 値は平文で書けない。`from_env: <環境変数名>` で指定する", val.Line, name)
	}
	var secret Secret
	for i := 0; i+1 < len(val.Content); i += 2 {
		k, v := val.Content[i], val.Content[i+1]
		if k.Value != "from_env" {
			return Secret{}, fmt.Errorf("line %d: secret %s: field %s は使えない。`from_env` だけを受け付ける", k.Line, name, k.Value)
		}
		secret.FromEnv = v.Value
	}
	return secret, nil
}

var (
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// topicPattern is GitHub's rule for topics: 小文字の英数字と - で、英数字で始まる 50 文字まで。
	topicPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}$`)
	colorPattern      = regexp.MustCompile(`^[0-9A-Fa-f]{6}$`)
	visibilities      = []string{"public", "private"}
	rulesetTargets    = []string{"branch", "tag", "push"}
	rulesetEnforcemts = []string{"active", "evaluate", "disabled"}
	// actionsPolicyEnforcements: evaluate は API の説明では GitHub Enterprise だけで使える
	actionsPolicyEnforcements = []string{"active", "evaluate", "disabled"}
)

// validate checks values that decoding into Settings alone cannot.
func (s *Settings) validate() error {
	var errs []error
	if t := s.ManagedTopic; t != "" && !topicPattern.MatchString(t) {
		errs = append(errs, fmt.Errorf("managed_topic: %q は topic として使えない (小文字の英数字と - で 50 文字まで)", t))
	}
	for _, t := range s.Topics {
		if !topicPattern.MatchString(t) {
			errs = append(errs, fmt.Errorf("topics: %q は topic として使えない (小文字の英数字と - で 50 文字まで)", t))
		}
	}
	errs = append(errs, validateRepository(s.Repository)...)
	errs = append(errs, validateSecurity(s.Security, s.Repository.Visibility)...)
	errs = append(errs, validateDependabotRunner(s.DependabotRunner, s.Repository.Visibility)...)
	errs = append(errs, validateVariables(s.Variables)...)
	errs = append(errs, validateSecrets("secrets", s.Secrets)...)
	errs = append(errs, validateSecrets("dependabot_secrets", s.DependabotSecrets)...)
	errs = append(errs, validateRulesets(s.Rulesets)...)
	errs = append(errs, validateActionsPolicies(s.ActionsPolicies)...)
	errs = append(errs, validateLabels(s.Labels)...)
	errs = append(errs, validateData("rulesets", s.Data.Rulesets, hasKey(s.Rulesets), validateNonEmptyName)...)
	errs = append(errs, validateData("actions_policies", s.Data.ActionsPolicies, hasKey(s.ActionsPolicies), validateNonEmptyName)...)
	errs = append(errs, validateData("variables", s.Data.Variables, hasKey(s.Variables), validateActionsName)...)
	errs = append(errs, validateData("secrets", s.Data.Secrets, hasKey(s.Secrets), validateActionsName)...)
	errs = append(errs, validateData("dependabot_secrets", s.Data.DependabotSecrets, hasKey(s.DependabotSecrets), validateActionsName)...)
	errs = append(errs, validateData("labels", s.Data.Labels, hasKey(s.Labels), validateNonEmptyName)...)
	return errors.Join(errs...)
}

// validateData checks the names of data.<section>. 同じ名前を section にも書くと管理するのかしないのかが決まらない。
func validateData(section string, names []string, declared func(string) bool, validName func(kind, name string) error) []error {
	kind := "data." + section
	var errs []error
	seen := map[string]bool{}
	for _, name := range names {
		errs = append(errs, validName(kind, name))
		if seen[name] {
			errs = append(errs, fmt.Errorf("%s.%s: 重複している", kind, name))
		}
		seen[name] = true
		if declared(name) {
			errs = append(errs, fmt.Errorf("%s.%s: %s にも宣言されている。管理するなら data から外す", kind, name, section))
		}
	}
	return errs
}

func hasKey[V any](m map[string]V) func(string) bool {
	return func(name string) bool {
		_, ok := m[name]
		return ok
	}
}

func validateLabels(labels map[string]Label) []error {
	var errs []error
	for _, name := range sortedKeys(labels) {
		if name == "" {
			errs = append(errs, errors.New("labels: 名前が空"))
		}
		if c := labels[name].Color; !colorPattern.MatchString(c) {
			errs = append(errs, fmt.Errorf("labels.%s.color: %q は # を付けない 6 桁の 16 進にする", name, c))
		}
	}
	return errs
}

// validateNonEmptyName rejects an empty name, the only rule on ruleset and label names.
func validateNonEmptyName(kind, name string) error {
	if name == "" {
		return fmt.Errorf("%s: 名前が空", kind)
	}
	return nil
}

func validateRepository(r Repository) []error {
	if v := r.Visibility; v != nil && !slices.Contains(visibilities, *v) {
		return []error{fmt.Errorf("repository.visibility: %q は %v のどれかにする", *v, visibilities)}
	}
	return nil
}

// validateSecurity rejects features that a personal account can use only on public repositories.
func validateSecurity(s Security, visibility *string) []error {
	if visibility == nil || *visibility != "private" {
		return nil
	}
	publicOnly := map[string]*bool{
		"secret_scanning":                 s.SecretScanning,
		"secret_scanning_push_protection": s.SecretScanningPushProtection,
		"private_vulnerability_reporting": s.PrivateVulnerabilityReporting,
		"codeql_default_setup":            s.CodeQLDefaultSetup,
	}
	var errs []error
	for _, key := range sortedKeys(publicOnly) {
		if publicOnly[key] != nil {
			errs = append(errs, fmt.Errorf("security.%s: private のリポジトリでは使えない。overlay で null にする", key))
		}
	}
	return errs
}

// validateDependabotRunner rejects a runner label on public repositories, where GitHub always uses the standard runners.
func validateDependabotRunner(runner string, visibility *string) []error {
	if strings.TrimSpace(runner) != runner {
		return []error{fmt.Errorf("dependabot_runner: %q は前後の空白を除いて書く", runner)}
	}
	if runner != "" && runner != DependabotRunnerStandard && visibility != nil && *visibility == "public" {
		return []error{fmt.Errorf("dependabot_runner: ラベル %q の runner は public のリポジトリでは使えない。%s にする", runner, DependabotRunnerStandard)}
	}
	return nil
}

func validateVariables(vars Variables) []error {
	var errs []error
	for _, name := range sortedKeys(vars) {
		errs = append(errs, validateActionsName("variables", name))
		if env := vars[name].FromEnv; env != "" && !envNamePattern.MatchString(env) {
			errs = append(errs, fmt.Errorf("variables.%s.from_env: %q は環境変数名として使えない", name, env))
		}
	}
	return errs
}

func validateRulesets(rulesets map[string]Ruleset) []error {
	var errs []error
	for _, name := range sortedKeys(rulesets) {
		errs = append(errs, rulesets[name].validate("rulesets."+name)...)
	}
	return errs
}

func validateActionsPolicies(policies map[string]ActionsPolicy) []error {
	var errs []error
	for _, name := range sortedKeys(policies) {
		path := "actions_policies." + name
		if name == "" {
			errs = append(errs, errors.New("actions_policies: 名前が空"))
		}
		p := policies[name]
		if !slices.Contains(actionsPolicyEnforcements, p.Enforcement) {
			errs = append(errs, fmt.Errorf("%s.enforcement: %q は %v のどれかにする", path, p.Enforcement, actionsPolicyEnforcements))
		}
		errs = append(errs, validateRuleTypes(path, p.Rules)...)
	}
	return errs
}

// validateRuleTypes requires type on every rule. 中身の parameters はそのまま API に渡す。
func validateRuleTypes(path string, rules []Rule) []error {
	var errs []error
	for i, rule := range rules {
		if rule.Type == "" {
			errs = append(errs, fmt.Errorf("%s.rules[%d].type: 必須", path, i))
		}
	}
	return errs
}

func validateSecrets(kind string, secrets Secrets) []error {
	var errs []error
	for _, name := range sortedKeys(secrets) {
		errs = append(errs, validateActionsName(kind, name))
		if env := secrets[name].FromEnv; !envNamePattern.MatchString(env) {
			errs = append(errs, fmt.Errorf("%s.%s.from_env: %q は環境変数名として使えない", kind, name, env))
		}
	}
	return errs
}

// validateActionsName checks the naming rules of Actions secrets and variables.
func validateActionsName(kind, name string) error {
	if !envNamePattern.MatchString(name) || strings.HasPrefix(strings.ToUpper(name), "GITHUB_") {
		return fmt.Errorf("%s.%s: 名前は英数字と _ で、数字や GITHUB_ で始められない", kind, name)
	}
	return nil
}

func (r Ruleset) validate(path string) []error {
	var errs []error
	if !slices.Contains(rulesetTargets, r.Target) {
		errs = append(errs, fmt.Errorf("%s.target: %q は %v のどれかにする", path, r.Target, rulesetTargets))
	}
	if !slices.Contains(rulesetEnforcemts, r.Enforcement) {
		errs = append(errs, fmt.Errorf("%s.enforcement: %q は %v のどれかにする", path, r.Enforcement, rulesetEnforcemts))
	}
	return append(errs, validateRuleTypes(path, r.Rules)...)
}

// Encode encodes v (Settings or a map of them) as YAML with 2-space indentation.
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode settings: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encode settings: %w", err)
	}
	return buf.Bytes(), nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
