package reconcile

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/usadamasa/gh-manage/internal/config"
)

// ActionOp is what an Action writes.
type ActionOp string

// Operations of an Action. 呼び出し側 (cli) が github.Client のメソッドに対応付けて実行する。
const (
	ActCreateRepository    ActionOp = "create_repository"
	ActUpdateRepository    ActionOp = "update_repository"
	ActSetTopics           ActionOp = "set_topics"
	ActUpsertRuleset       ActionOp = "upsert_ruleset"
	ActDeleteRuleset       ActionOp = "delete_ruleset"
	ActUpsertActionsPolicy ActionOp = "upsert_actions_policy"
	ActDeleteActionsPolicy ActionOp = "delete_actions_policy"
	ActCreateVariable      ActionOp = "create_variable"
	ActUpdateVariable      ActionOp = "update_variable"
	ActDeleteVariable      ActionOp = "delete_variable"
	ActPutSecret           ActionOp = "put_secret"
	ActDeleteSecret        ActionOp = "delete_secret"
	ActUpsertLabel         ActionOp = "upsert_label"
	ActDeleteLabel         ActionOp = "delete_label"
	ActUpdateSecurity      ActionOp = "update_security"
	ActSetDependabotRunner ActionOp = "set_dependabot_runner"
)

// Kinds as they appear in Change.Kind (and Action.Kind for secrets).
const (
	KindSecret           = "secret"
	KindDependabotSecret = "dependabot_secret" // #nosec G101 -- 種類の名前で、資格情報ではない
	KindLabel            = "label"
	KindActionsPolicy    = "actions_policy"
	KindSecurity         = "security"
	KindDependabotRunner = "dependabot_runner"
)

// Action is one write to GitHub. 使うフィールドは Op で決まる。
// secret の値は持たない。cli が Secret.FromEnv の環境変数から読む。
type Action struct {
	Op            ActionOp
	Repository    config.Repository    // ActCreateRepository
	Fields        map[string]any       // ActUpdateRepository
	Topics        []string             // ActSetTopics
	Name          string               // ruleset, variable, secret and label actions
	Ruleset       config.Ruleset       // ActUpsertRuleset
	ActionsPolicy config.ActionsPolicy // ActUpsertActionsPolicy
	Label         config.Label         // ActUpsertLabel
	Value         string               // ActCreateVariable / ActUpdateVariable / ActSetDependabotRunner
	Kind          string               // ActPutSecret / ActDeleteSecret: KindSecret or KindDependabotSecret
	Secret        config.Secret        // ActPutSecret
	Security      config.Security      // ActUpdateSecurity: nil のキーは書かない
}

// CheckPublish rejects plans that turn a private repository public.
// apply の前に呼び、--allow-publish が無ければ 1 件も書き込まずに止める。
func CheckPublish(plans []RepoPlan) error {
	var errs []error
	for _, p := range plans {
		for _, c := range p.Changes {
			if c.Kind == "repository" && c.Key == "visibility" && c.Old == "private" && c.New == "public" {
				errs = append(errs, fmt.Errorf("%s: private を public にする変更は --allow-publish が要る", p.Repo))
			}
		}
	}
	return errors.Join(errs...)
}

// Actions turns the changes of p into writes, in order.
// desired は p を作ったときの宣言で、ruleset は宣言全体を書き込む。
// secret は値の差分が見えないので、宣言したものを差分の有無にかかわらず毎回書き直す。
func Actions(p RepoPlan, desired *config.Settings) ([]Action, error) {
	if p.Skipped {
		return nil, nil
	}
	if len(p.Changes) == 1 && p.Changes[0].Kind == "repository" && p.Changes[0].Op == OpCreate {
		return createActions(desired)
	}

	var acts []Action
	fields := map[string]any{}
	var topics []string
	var upserts, deletes []string
	for _, c := range p.Changes {
		switch {
		case c.Kind == "repository":
			fields[c.Key] = c.New
		case c.Kind == "topics":
			// plan が managed topic を足した結果を書く
			topics, _ = c.New.([]string)
		case c.Kind == "ruleset" && c.Op == OpDelete:
			deletes = append(deletes, c.Name)
		case c.Kind == "ruleset" && !slices.Contains(upserts, c.Name):
			upserts = append(upserts, c.Name)
		}
	}
	if len(fields) > 0 {
		acts = append(acts, Action{Op: ActUpdateRepository, Fields: fields})
	}
	if topics != nil {
		acts = append(acts, Action{Op: ActSetTopics, Topics: topics})
	}
	acts = append(acts, rulesetActions(desired, upserts, deletes)...)
	acts = append(acts, actionsPolicyActions(p.Changes, desired.ActionsPolicies)...)
	acts = append(acts, variableActions(p.Changes, desired.Variables)...)
	acts = append(acts, secretActions(KindSecret, p.Changes, desired.Secrets)...)
	acts = append(acts, secretActions(KindDependabotSecret, p.Changes, desired.DependabotSecrets)...)
	acts = append(acts, labelActions(p.Changes, desired.Labels)...)
	if slices.ContainsFunc(p.Changes, func(c Change) bool { return c.Kind == KindDependabotRunner }) {
		acts = append(acts, dependabotRunnerActions(desired.DependabotRunner)...)
	}
	return append(acts, securityActions(changedSecurity(p.Changes, desired.Security))...), nil
}

// changedSecurity keeps only the fields of desired that the plan changes.
func changedSecurity(changes []Change, desired config.Security) config.Security {
	var out config.Security
	d, o := reflect.ValueOf(desired), reflect.ValueOf(&out).Elem()
	for i := range d.NumField() {
		key := jsonKey(d.Type().Field(i))
		if slices.ContainsFunc(changes, func(c Change) bool { return c.Kind == KindSecurity && c.Key == key }) {
			o.Field(i).Set(d.Field(i))
		}
	}
	return out
}

// securityActions writes sec once. 書き込みの途中で失敗しうる CodeQL を含むので、ほかの Action の後に置く。
func securityActions(sec config.Security) []Action {
	if sec == (config.Security{}) {
		return nil
	}
	return []Action{{Op: ActUpdateSecurity, Security: sec}}
}

// dependabotRunnerActions sets the runner of Dependabot. 空 (宣言していない) なら何も書かない。
func dependabotRunnerActions(runner string) []Action {
	if runner == "" {
		return nil
	}
	return []Action{{Op: ActSetDependabotRunner, Value: runner}}
}

// labelActions writes each changed label once with its whole declaration, and deletes the pruned ones.
func labelActions(changes []Change, desired map[string]config.Label) []Action {
	var acts []Action
	var seen []string
	for _, c := range changes {
		switch {
		case c.Kind != KindLabel:
		case c.Op == OpDelete:
			acts = append(acts, Action{Op: ActDeleteLabel, Name: c.Name})
		case !slices.Contains(seen, c.Name):
			seen = append(seen, c.Name)
			acts = append(acts, Action{Op: ActUpsertLabel, Name: c.Name, Label: desired[c.Name]})
		}
	}
	return acts
}

// actionsPolicyActions writes each changed Actions policy once with its whole declaration, and deletes the pruned ones.
func actionsPolicyActions(changes []Change, desired map[string]config.ActionsPolicy) []Action {
	var acts []Action
	var seen []string
	for _, c := range changes {
		switch {
		case c.Kind != KindActionsPolicy:
		case c.Op == OpDelete:
			acts = append(acts, Action{Op: ActDeleteActionsPolicy, Name: c.Name})
		case !slices.Contains(seen, c.Name):
			seen = append(seen, c.Name)
			acts = append(acts, Action{Op: ActUpsertActionsPolicy, Name: c.Name, ActionsPolicy: desired[c.Name]})
		}
	}
	return acts
}

// createActions makes the repository and then writes every declared setting.
func createActions(desired *config.Settings) ([]Action, error) {
	acts := []Action{{Op: ActCreateRepository, Repository: desired.Repository}}
	fields, err := declaredFields(desired.Repository)
	if err != nil {
		return nil, err
	}
	if len(fields) > 0 {
		acts = append(acts, Action{Op: ActUpdateRepository, Fields: fields})
	}
	if topics := desiredTopics(desired, nil); topics != nil {
		acts = append(acts, Action{Op: ActSetTopics, Topics: topics})
	}
	acts = append(acts, rulesetActions(desired, sortedKeys(desired.Rulesets), nil)...)
	for _, name := range sortedKeys(desired.ActionsPolicies) {
		acts = append(acts, Action{Op: ActUpsertActionsPolicy, Name: name, ActionsPolicy: desired.ActionsPolicies[name]})
	}
	for _, name := range sortedKeys(desired.Variables) {
		acts = append(acts, Action{Op: ActCreateVariable, Name: name, Value: desired.Variables[name].Value})
	}
	acts = append(acts, secretActions(KindSecret, nil, desired.Secrets)...)
	acts = append(acts, secretActions(KindDependabotSecret, nil, desired.DependabotSecrets)...)
	// auto_init で既定ラベルが付くので、同名があっても書けるよう upsert にする
	for _, name := range sortedKeys(desired.Labels) {
		acts = append(acts, Action{Op: ActUpsertLabel, Name: name, Label: desired.Labels[name]})
	}
	acts = append(acts, dependabotRunnerActions(desired.DependabotRunner)...)
	// 作った直後は CodeQL の対象の言語が無い。コードが入った後の plan で差分になる
	sec := desired.Security
	sec.CodeQLDefaultSetup = nil
	return append(acts, securityActions(sec)...), nil
}

func rulesetActions(desired *config.Settings, upserts, deletes []string) []Action {
	var acts []Action
	for _, name := range upserts {
		acts = append(acts, Action{Op: ActUpsertRuleset, Name: name, Ruleset: desired.Rulesets[name]})
	}
	for _, name := range deletes {
		acts = append(acts, Action{Op: ActDeleteRuleset, Name: name})
	}
	return acts
}

// variableOps maps the Op of a variable Change to its write.
var variableOps = map[Op]ActionOp{OpCreate: ActCreateVariable, OpUpdate: ActUpdateVariable, OpDelete: ActDeleteVariable}

func variableActions(changes []Change, desired config.Variables) []Action {
	var acts []Action
	for _, c := range changes {
		if c.Kind == "variable" {
			acts = append(acts, Action{Op: variableOps[c.Op], Name: c.Name, Value: desired[c.Name].Value})
		}
	}
	return acts
}

// secretActions puts every declared secret of kind and then deletes the ones the plan prunes.
func secretActions(kind string, changes []Change, desired config.Secrets) []Action {
	var acts []Action
	for _, name := range sortedKeys(desired) {
		acts = append(acts, Action{Op: ActPutSecret, Kind: kind, Name: name, Secret: desired[name]})
	}
	for _, c := range changes {
		if c.Kind == kind && c.Op == OpDelete {
			acts = append(acts, Action{Op: ActDeleteSecret, Kind: kind, Name: c.Name})
		}
	}
	return acts
}

// declaredFields returns the non-nil fields of r keyed by their API names.
func declaredFields(r config.Repository) (map[string]any, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("encode repository: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("encode repository: %w", err)
	}
	return m, nil
}
