package wbrules

import (
	"context"

	"github.com/robfig/cron/v3"
	"github.com/stretchr/objx"
	"github.com/wirenboard/wbgong"
)

const (
	RULE_OR_COND_CAPACITY = 10
)

type CheckMode int8

const (
	CheckModeNone CheckMode = iota
	CheckModeWithEvent
	CheckModeIndependent
)

type DepTracker interface {
	StartTrackingDeps()
	StoreRuleControlSpec(rule *Rule, ctrlSpec ControlSpec)
	StoreRuleDeps(rule *Rule)
	SetUninitializedRule(rule *Rule)
}

type Cron interface {
	AddFunc(spec string, cmd func()) (cron.EntryID, error)
	Remove(id cron.EntryID)
	Start()
	Stop() context.Context
}

type RuleCondition interface {
	// Check checks whether the rule should be run
	// and returns a boolean value indicating whether
	// it should be run and an optional value
	// to be passed as newValue to the rule. In
	// case nil is returned as the optional value,
	// the value of cell must be used.
	RequireInitialization() bool
	ResetInitialization()
	Check(e *ControlChangeEvent) (bool, any)
	GetControlSpecs() []ControlSpec
}

type RuleConditionBase struct{}

func (ruleCond *RuleConditionBase) RequireInitialization() bool {
	return true
}

func (ruleCond *RuleConditionBase) ResetInitialization() {}

func (ruleCond *RuleConditionBase) Check(e *ControlChangeEvent) (bool, any) {
	return false, nil
}

func (ruleCond *RuleConditionBase) GetControlSpecs() []ControlSpec {
	return []ControlSpec{}
}

type SimpleCallbackCondition struct {
	RuleConditionBase
	cond func() bool
}

type LevelTriggeredRuleCondition struct {
	SimpleCallbackCondition
}

func NewLevelTriggeredRuleCondition(cond func() bool) *LevelTriggeredRuleCondition {
	return &LevelTriggeredRuleCondition{
		SimpleCallbackCondition: SimpleCallbackCondition{cond: cond},
	}
}

func (ruleCond *LevelTriggeredRuleCondition) Check(e *ControlChangeEvent) (bool, any) {
	return ruleCond.cond(), nil
}

type DestroyedRuleCondition struct {
	RuleConditionBase
}

func NewDestroyedRuleCondition() *DestroyedRuleCondition {
	return &DestroyedRuleCondition{}
}

func (ruleCond *DestroyedRuleCondition) Check(e *ControlChangeEvent) (bool, any) {
	panic("invoking a destroyed rule")
}

type EdgeTriggeredRuleCondition struct {
	SimpleCallbackCondition
	prevCondValue bool
	firstRun      bool
}

func NewEdgeTriggeredRuleCondition(cond func() bool) *EdgeTriggeredRuleCondition {
	return &EdgeTriggeredRuleCondition{
		SimpleCallbackCondition: SimpleCallbackCondition{cond: cond},
		prevCondValue:           false,
		firstRun:                false,
	}
}

func (ruleCond *EdgeTriggeredRuleCondition) Check(e *ControlChangeEvent) (bool, any) {
	current := ruleCond.cond()
	shouldFire := current && (ruleCond.firstRun || current != ruleCond.prevCondValue)
	ruleCond.prevCondValue = current
	ruleCond.firstRun = false
	return shouldFire, nil
}

type CellChangedRuleCondition struct {
	RuleConditionBase
	ctrlSpec ControlSpec
}

func NewCellChangedRuleCondition(ctrlSpec ControlSpec) (*CellChangedRuleCondition, error) {
	return &CellChangedRuleCondition{
		ctrlSpec: ctrlSpec,
	}, nil
}

func (ruleCond *CellChangedRuleCondition) RequireInitialization() bool {
	return false
}

func (ruleCond *CellChangedRuleCondition) GetControlSpecs() []ControlSpec {
	return []ControlSpec{ruleCond.ctrlSpec}
}

func (ruleCond *CellChangedRuleCondition) Check(e *ControlChangeEvent) (bool, any) {
	if e == nil || e.Spec != ruleCond.ctrlSpec {
		return false, nil
	}

	if !e.IsComplete {
		wbgong.Debug.Printf("skipping rule due to incomplete cell in whenChanged: %s", e.Spec)
		return false, nil
	}

	if (e.ControlType != wbgong.CONV_TYPE_PUSHBUTTON && e.PrevValue == nil) || (e.IsRetained && e.PrevValue == e.Value) {
		return false, nil
	}

	return true, nil
}

type FuncValueChangedRuleCondition struct {
	RuleConditionBase
	thunk    func() any
	oldValue any
}

func NewFuncValueChangedRuleCondition(f func() any) *FuncValueChangedRuleCondition {
	return &FuncValueChangedRuleCondition{
		thunk:    f,
		oldValue: nil,
	}
}

func (ruleCond *FuncValueChangedRuleCondition) Check(e *ControlChangeEvent) (bool, any) {
	if e != nil {
		if !e.IsComplete {
			wbgong.Info.Printf("skipping rule due to incomplete cell in whenChanged: %s", e.Spec)
			return false, nil
		}
		if (e.ControlType != wbgong.CONV_TYPE_PUSHBUTTON && e.PrevValue == nil) || (e.IsRetained && e.PrevValue == e.Value) {
			return false, nil
		}
	}

	v := ruleCond.thunk()
	if ruleCond.oldValue == v {
		return false, nil
	}
	ruleCond.oldValue = v
	return true, v
}

type OrRuleCondition struct {
	RuleConditionBase
	initialized bool
	conds       []RuleCondition
}

func NewOrRuleCondition(conds []RuleCondition) *OrRuleCondition {
	ret := &OrRuleCondition{initialized: false, conds: conds}
	if !ret.RequireInitialization() {
		ret.initialized = true
	}
	return ret
}

func (ruleCond *OrRuleCondition) RequireInitialization() bool {
	for i := range ruleCond.conds {
		if ruleCond.conds[i].RequireInitialization() {
			return true
		}
	}
	return false
}

func (ruleCond *OrRuleCondition) ResetInitialization() {
	ruleCond.initialized = !ruleCond.RequireInitialization()
}

func (ruleCond *OrRuleCondition) GetControlSpecs() []ControlSpec {
	r := make([]ControlSpec, 0, RULE_OR_COND_CAPACITY)
	for _, cond := range ruleCond.conds {
		r = append(r, cond.GetControlSpecs()...)
	}
	return r
}

func (ruleCond *OrRuleCondition) Check(e *ControlChangeEvent) (bool, any) {
	// if condition is not initialized, we need to check all subconditions to collect deps
	// 'Or' condition is initialized by default if no subconditions requires initialization
	var res = false
	var newValue any
	var gotValue = false

	for _, cond := range ruleCond.conds {
		if shouldFire, newVal := cond.Check(e); shouldFire {
			// this condition is to keep
			if !ruleCond.initialized {
				if !gotValue {
					gotValue = true
					newValue = newVal
					res = true
				}
			} else {
				return true, newVal
			}
		}
	}

	ruleCond.initialized = true
	return res, newValue
}

type CronRuleCondition struct {
	RuleConditionBase
	spec    string
	entryId cron.EntryID
}

func NewCronRuleCondition(spec string) *CronRuleCondition {
	return &CronRuleCondition{spec: spec, entryId: 0}
}

func (ruleCond *CronRuleCondition) MaybeAddToCron(cron Cron, thunk func()) (err error) {
	ruleCond.entryId, err = cron.AddFunc(ruleCond.spec, thunk)
	return
}

// RuleId is returned from defineRule to control rule
type RuleId uint32

type Rule struct {
	tracker       DepTracker
	id            RuleId
	context       *ESContext
	name          string // optional, but will be checked for redefinition if set
	cond          RuleCondition
	then          ESCallbackFunc
	checkMode     CheckMode
	isIndependent bool
	hasDeps       bool
	enabled       bool
}

func NewRule(tracker DepTracker, id RuleId, name string, cond RuleCondition, then ESCallbackFunc) *Rule {
	rule := &Rule{
		tracker:       tracker,
		id:            id,
		name:          name,
		cond:          cond,
		then:          then,
		checkMode:     CheckModeNone,
		isIndependent: false,
		hasDeps:       false,
		enabled:       true,
	}
	rule.StoreInitiallyKnownDeps()
	return rule
}

func (rule *Rule) StoreInitiallyKnownDeps() {
	for _, ctrlSpec := range rule.cond.GetControlSpecs() {
		rule.tracker.StoreRuleControlSpec(rule, ctrlSpec)
		rule.hasDeps = true
	}
	if rule.cond.RequireInitialization() {
		rule.cond.ResetInitialization()
		rule.tracker.SetUninitializedRule(rule)
	}
}

func (rule *Rule) SetCheckMode(mode CheckMode) {
	rule.checkMode = mode
}

func (rule *Rule) Check(e *ControlChangeEvent) {
	if e != nil && rule.checkMode == CheckModeNone {
		// Don't invoke js if no cells mentioned in the
		// condition callback changed. If rules are run
		// not due to a cell being changed, still need
		// to call JS though.
		return
	}
	rule.tracker.StartTrackingDeps()

	noDeps := rule.checkMode == CheckModeIndependent
	rule.checkMode = CheckModeNone

	var shouldFire bool
	var newValue any

	if noDeps {
		shouldFire, newValue = rule.cond.Check(nil)
	} else {
		shouldFire, newValue = rule.cond.Check(e)
	}

	rule.tracker.StoreRuleDeps(rule)

	if !rule.enabled || !shouldFire {
		return
	}

	var args objx.Map
	if newValue != nil {
		args = objx.New(map[string]any{
			"newValue": newValue,
		})
	} else if !noDeps && e != nil {
		args = objx.New(map[string]any{
			"device":   e.Spec.DeviceId,
			"cell":     e.Spec.ControlId,
			"newValue": e.Value,
		})
	}

	if wbgong.DebuggingEnabled() {
		wbgong.Debug.Printf("[rule] firing Rule ruleId=%d", rule.id)
	}
	rule.then(args)
}

func (rule *Rule) MaybeAddToCron(cron Cron) {
	if !rule.enabled {
		return
	}
	if cronCond, ok := rule.cond.(*CronRuleCondition); ok {
		err := cronCond.MaybeAddToCron(cron, func() {
			if rule.then != nil {
				rule.then(nil)
			}
		})
		rule.isIndependent = err == nil
		if err != nil {
			wbgong.Error.Printf("rule %s: invalid cron spec: %s", rule.name, err)
		}
	}
}

func (rule *Rule) Destroy() {
	rule.then = nil
	rule.cond = NewDestroyedRuleCondition()
}

// IsIndependent() returns true if the rule doesn't use any controls for
// its condition yet shouldn't be invoked upon every RunRules().
// This is currently used for cron rules.
func (rule *Rule) IsIndependent() bool {
	return rule.isIndependent
}

// HasDeps checks whether the rule has dependencies
func (rule *Rule) HasDeps() bool {
	return rule.isIndependent || rule.hasDeps
}

func (rule *Rule) SetState(state bool, cron Cron) {
	rule.enabled = state

	if cronCond, ok := rule.cond.(*CronRuleCondition); ok {
		if state {
			if cronCond.entryId == 0 {
				rule.MaybeAddToCron(cron)
			}
		} else {
			if cronCond.entryId != 0 {
				cron.Remove(cronCond.entryId)
				cronCond.entryId = 0
			}
		}
	}
}
