// Package reconcile computes the difference between desired and live settings.
package reconcile

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/usadamasa/gh-manage/internal/config"
)

// Op is what a Change does.
type Op string

// Ops of a Change.
const (
	OpCreate Op = "create"
	OpUpdate Op = "update"
	OpDelete Op = "delete"
)

// Change is one difference between desired and live.
type Change struct {
	Op   Op     `json:"op"`
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	Key  string `json:"key,omitempty"`
	Old  any    `json:"old,omitempty"`
	New  any    `json:"new,omitempty"`
}

// RepoPlan is the plan of one repository.
type RepoPlan struct {
	Repo    string   `json:"repo"`
	Skipped bool     `json:"skipped,omitempty"`
	Changes []Change `json:"changes,omitempty"`
	Notices []string `json:"notices,omitempty"`
}

// HasChanges reports whether applying the plan would change anything.
func (p RepoPlan) HasChanges() bool {
	return len(p.Changes) > 0
}

// Skip is the plan of a repository that is not reconciled, such as an archived one.
func Skip(repo, reason string) RepoPlan {
	return RepoPlan{Repo: repo, Skipped: true, Notices: []string{reason}}
}

// Plan compares desired with live. live が nil ならリポジトリが存在しない。
//
// 比較の原則は 1 つ: desired に書いたキーが live と一致すれば同じ。live にだけあるキーは無視する。
func Plan(repo string, desired, live *config.Settings) RepoPlan {
	p := &RepoPlan{Repo: repo}
	if live == nil {
		p.add(Change{Op: OpCreate, Kind: "repository"})
		return *p
	}
	p.compareFields("repository", desired.Repository, live.Repository)
	p.planTopics(desiredTopics(desired, live.Topics), live.Topics)
	p.planSecurity(desired.Security, live.Security)
	p.planDependabotRunner(desired.DependabotRunner, live.DependabotRunner)
	p.planRulesets(desired, live)
	p.planActionsPolicies(desired, live)
	p.planVariables(desired, live)
	p.planSecrets(KindSecret, "secrets", desired.Secrets, live.Secrets, desired.Data.Secrets, desired.Prune.Secrets)
	p.planSecrets(KindDependabotSecret, "dependabot_secrets", desired.DependabotSecrets, live.DependabotSecrets, desired.Data.DependabotSecrets, desired.Prune.DependabotSecrets)
	p.planLabels(desired, live)
	return *p
}

// CheckData reports every data resource that live does not have. live が nil ならリポジトリが無いので全部無い。
func CheckData(repo string, desired, live *config.Settings) error {
	if live == nil {
		live = &config.Settings{}
	}
	var errs []error
	errs = append(errs, missingData(repo, "ruleset", desired.Data.Rulesets, live.Rulesets)...)
	errs = append(errs, missingData(repo, KindActionsPolicy, desired.Data.ActionsPolicies, live.ActionsPolicies)...)
	errs = append(errs, missingData(repo, "variable", desired.Data.Variables, live.Variables)...)
	errs = append(errs, missingData(repo, KindSecret, desired.Data.Secrets, live.Secrets)...)
	errs = append(errs, missingData(repo, KindDependabotSecret, desired.Data.DependabotSecrets, live.DependabotSecrets)...)
	errs = append(errs, missingData(repo, KindLabel, desired.Data.Labels, live.Labels)...)
	return errors.Join(errs...)
}

func missingData[V any](repo, kind string, names []string, live map[string]V) []error {
	var errs []error
	for _, name := range names {
		if _, ok := live[name]; !ok {
			errs = append(errs, fmt.Errorf("%s: data %s %s が live に無い", repo, kind, name))
		}
	}
	return errs
}

func (p *RepoPlan) add(c Change) {
	p.Changes = append(p.Changes, c)
}

// undeclared deletes a live-only resource when prune is on, and only notices it otherwise.
func (p *RepoPlan) undeclared(kind, section, name string, prune bool) {
	if prune {
		p.add(Change{Op: OpDelete, Kind: kind, Name: name})
		return
	}
	p.Notices = append(p.Notices, fmt.Sprintf("%s %s は宣言されていない (prune.%s: false なので残す)", kind, name, section))
}

// planSecurity compares the declared security features.
// 対象の言語が無いリポジトリで CodeQL を差分にすると、書き込めない変更が plan に残り続けるので notice にする。
func (p *RepoPlan) planSecurity(desired, live config.Security) {
	if desired.CodeQLDefaultSetup != nil && live.CodeQLDefaultSetup == nil {
		desired.CodeQLDefaultSetup = nil
		p.Notices = append(p.Notices, "security.codeql_default_setup は CodeQL の対象の言語が無いので比べない")
	}
	p.compareFields(KindSecurity, desired, live)
}

// planDependabotRunner compares the runner of Dependabot. 宣言していなければ比べない。
func (p *RepoPlan) planDependabotRunner(desired, live string) {
	if desired != "" && desired != live {
		p.add(Change{Op: OpUpdate, Kind: KindDependabotRunner, Old: live, New: desired})
	}
}

// compareFields compares only the fields declared (non-nil) in desired.
// desired と live は同じ型で、フィールドがすべてポインタの struct にする。
func (p *RepoPlan) compareFields(kind string, desired, live any) {
	dv, lv := reflect.ValueOf(desired), reflect.ValueOf(live)
	for i := range dv.NumField() {
		d := dv.Field(i)
		if d.IsNil() {
			continue
		}
		var old any
		if l := lv.Field(i); !l.IsNil() {
			old = l.Elem().Interface()
		}
		if newValue := d.Elem().Interface(); old != newValue {
			p.add(Change{Op: OpUpdate, Kind: kind, Key: jsonKey(dv.Type().Field(i)), Old: old, New: newValue})
		}
	}
}

// jsonKey returns the JSON name of a struct field.
func jsonKey(f reflect.StructField) string {
	key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return key
}

// desiredTopics returns the topics a repository should have: the declared ones plus the managed topic.
// topics を宣言していなければ live の topics を土台にして marker だけ足す。どちらも無ければ nil (比べない)。
func desiredTopics(desired *config.Settings, live []string) []string {
	if desired.ManagedTopic == "" {
		return desired.Topics
	}
	base := desired.Topics
	if base == nil {
		base = live
	}
	out := sortedCopy(base)
	if !slices.Contains(out, desired.ManagedTopic) {
		out = append(out, desired.ManagedTopic)
		sort.Strings(out)
	}
	return out
}

// planTopics compares topics as a set.
func (p *RepoPlan) planTopics(desired, live []string) {
	if desired == nil {
		return
	}
	d, l := sortedCopy(desired), sortedCopy(live)
	if !slices.Equal(d, l) {
		p.add(Change{Op: OpUpdate, Kind: "topics", Old: l, New: d})
	}
}

// rulesetKeys is the order in which ruleset fields are compared and printed.
var rulesetKeys = []string{"target", "enforcement", "bypass_actors", "conditions", "rules"}

func (p *RepoPlan) planRulesets(desired, live *config.Settings) {
	for _, name := range sortedKeys(desired.Rulesets) {
		l, ok := live.Rulesets[name]
		if !ok {
			p.add(Change{Op: OpCreate, Kind: "ruleset", Name: name})
			continue
		}
		p.compareKeys("ruleset", name, rulesetKeys, asMap(desired.Rulesets[name]), asMap(l))
	}
	for _, name := range sortedKeys(live.Rulesets) {
		if _, ok := desired.Rulesets[name]; !ok && !slices.Contains(desired.Data.Rulesets, name) {
			p.undeclared("ruleset", "rulesets", name, desired.Prune.Rulesets)
		}
	}
}

// actionsPolicyKeys is the order in which Actions policy fields are compared and printed.
var actionsPolicyKeys = []string{"enforcement", "conditions", "rules"}

// planActionsPolicies compares Actions policies by name the same way as rulesets.
func (p *RepoPlan) planActionsPolicies(desired, live *config.Settings) {
	for _, name := range sortedKeys(desired.ActionsPolicies) {
		l, ok := live.ActionsPolicies[name]
		if !ok {
			p.add(Change{Op: OpCreate, Kind: KindActionsPolicy, Name: name})
			continue
		}
		p.compareKeys(KindActionsPolicy, name, actionsPolicyKeys, asMap(desired.ActionsPolicies[name]), asMap(l))
	}
	for _, name := range sortedKeys(live.ActionsPolicies) {
		if _, ok := desired.ActionsPolicies[name]; !ok && !slices.Contains(desired.Data.ActionsPolicies, name) {
			p.undeclared(KindActionsPolicy, "actions_policies", name, desired.Prune.ActionsPolicies)
		}
	}
}

// compareKeys adds an update for each key declared in desired whose value live does not match.
// rules は type で突き合わせ、ほかのキーは subset で比べる。
func (p *RepoPlan) compareKeys(kind, name string, keys []string, desired, live map[string]any) {
	for _, key := range keys {
		dv, declared := desired[key]
		if !declared {
			continue
		}
		equal, old := subset(dv, live[key]), narrow(dv, live[key])
		if key == "rules" {
			equal, old = rulesEqual(dv, live[key]), narrowRules(dv, live[key])
		}
		if !equal {
			p.add(Change{Op: OpUpdate, Kind: kind, Name: name, Key: key, Old: old, New: dv})
		}
	}
}

func (p *RepoPlan) planVariables(desired, live *config.Settings) {
	for _, name := range sortedKeys(desired.Variables) {
		d := desired.Variables[name]
		l, ok := live.Variables[name]
		switch {
		case !ok:
			p.add(Change{Op: OpCreate, Kind: "variable", Name: name})
		case d.FromEnv != "" && d.Value == "":
			// 環境変数が無いと値が分からない。apply はこの状態で止まるので、plan は比べずに進める
			p.Notices = append(p.Notices, fmt.Sprintf("variable %s は環境変数 %s が無いので値を比べない", name, d.FromEnv))
		case l.Value != d.Value:
			p.add(Change{Op: OpUpdate, Kind: "variable", Name: name, Old: l.Value, New: d.Value})
		}
	}
	for _, name := range sortedKeys(live.Variables) {
		if _, ok := desired.Variables[name]; !ok && !slices.Contains(desired.Data.Variables, name) {
			p.undeclared("variable", "variables", name, desired.Prune.Variables)
		}
	}
}

// planSecrets compares only presence: the API does not return secret values.
func (p *RepoPlan) planSecrets(kind, section string, desired, live config.Secrets, data []string, prune bool) {
	for _, name := range sortedKeys(desired) {
		if _, ok := live[name]; !ok {
			p.add(Change{Op: OpCreate, Kind: kind, Name: name})
		}
	}
	for _, name := range sortedKeys(live) {
		if _, ok := desired[name]; !ok && !slices.Contains(data, name) {
			p.undeclared(kind, section, name, prune)
		}
	}
}

// planLabels compares color (大文字小文字を問わない) and description by name.
// labels を宣言していなければ比べない。どのリポジトリにもある既定ラベルを notice に出さないため。
func (p *RepoPlan) planLabels(desired, live *config.Settings) {
	if desired.Labels == nil {
		return
	}
	for _, name := range sortedKeys(desired.Labels) {
		d := desired.Labels[name]
		l, ok := live.Labels[name]
		if !ok {
			p.add(Change{Op: OpCreate, Kind: KindLabel, Name: name})
			continue
		}
		if !strings.EqualFold(d.Color, l.Color) {
			p.add(Change{Op: OpUpdate, Kind: KindLabel, Name: name, Key: "color", Old: l.Color, New: d.Color})
		}
		if d.Description != l.Description {
			p.add(Change{Op: OpUpdate, Kind: KindLabel, Name: name, Key: "description", Old: l.Description, New: d.Description})
		}
	}
	for _, name := range sortedKeys(live.Labels) {
		if _, ok := desired.Labels[name]; !ok && !slices.Contains(desired.Data.Labels, name) {
			p.undeclared(KindLabel, "labels", name, desired.Prune.Labels)
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedCopy(s []string) []string {
	out := slices.Clone(s)
	if out == nil {
		out = []string{}
	}
	sort.Strings(out)
	return out
}
