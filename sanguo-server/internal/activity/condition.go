package activity

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type ConditionExpr struct {
	All  []ConditionExpr `json:"all,omitempty"`
	Any  []ConditionExpr `json:"any,omitempty"`
	Rule *Rule           `json:"rule,omitempty"`
}

type Rule struct {
	Operator       string `json:"operator"`
	Metric         string `json:"metric"`
	Subject        string `json:"subject,omitempty"`
	Target         int64  `json:"target"`
	MinEventAmount int64  `json:"min_event_amount,omitempty"`
	DailyMinAmount int64  `json:"daily_min_amount,omitempty"`
	Consecutive    bool   `json:"consecutive,omitempty"`
	key            string
}

type ConditionResult struct {
	Operator string            `json:"operator,omitempty"`
	Metric   string            `json:"metric,omitempty"`
	Subject  string            `json:"subject,omitempty"`
	Value    int64             `json:"value"`
	Target   int64             `json:"target,omitempty"`
	Met      bool              `json:"met"`
	All      []ConditionResult `json:"all,omitempty"`
	Any      []ConditionResult `json:"any,omitempty"`
}

type StateReader func(context.Context, model.Role, string) (int64, error)

type stateBinding struct {
	reader  StateReader
	subject func(string) bool
}

type StateRegistry struct {
	bindings map[string]stateBinding
}

// Register is called during startup. The optional validator checks the
// configured subject, for example a required catalog asset ID.
func (r *StateRegistry) Register(metric string, reader StateReader, subject ...func(string) bool) error {
	if !validKey(metric) || reader == nil || r.bindings[metric].reader != nil ||
		len(subject) > 1 || len(subject) == 1 && subject[0] == nil {
		return fmt.Errorf("register activity state %q: %w", metric, ErrInvalid)
	}
	binding := stateBinding{reader: reader}
	if len(subject) == 1 {
		binding.subject = subject[0]
	}
	if r.bindings == nil {
		r.bindings = make(map[string]stateBinding)
	}
	r.bindings[metric] = binding
	return nil
}

func validKey(key string) bool {
	if len(key) == 0 || len(key) > 64 {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '_' || c == '-' || c == '.' || c == ':') {
			return false
		}
	}
	return true
}

func validSubject(subject string) bool {
	if len(subject) > 128 || !utf8.ValidString(subject) {
		return false
	}
	for _, c := range subject {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

func compileCondition(expr ConditionExpr, registry *StateRegistry, track func(Rule)) error {
	nodes := 0
	var visit func(ConditionExpr, int) error
	visit = func(expr ConditionExpr, depth int) error {
		nodes++
		if depth > 12 || nodes > 256 {
			return ErrInvalid
		}
		group := expr.All
		if expr.Any != nil {
			if group != nil {
				return ErrInvalid
			}
			group = expr.Any
		}
		if group != nil {
			if expr.Rule != nil || len(group) == 0 || len(group) > 32 {
				return ErrInvalid
			}
			for _, branch := range group {
				if err := visit(branch, depth+1); err != nil {
					return err
				}
			}
			return nil
		}
		r := expr.Rule
		if r == nil || !validKey(r.Metric) || !validSubject(r.Subject) || r.Target <= 0 ||
			r.MinEventAmount < 0 || r.DailyMinAmount < 0 ||
			r.Operator != "count" && r.MinEventAmount != 0 ||
			r.Operator != "distinct_days" && (r.DailyMinAmount != 0 || r.Consecutive) {
			return ErrInvalid
		}
		switch r.Operator {
		case "sum", "count", "max", "distinct_days":
			// Equal reductions share a stored accumulator, even when they
			// appear in different templates or have different target values.
			r.key = r.Operator + "\x00" + r.Metric + "\x00" + r.Subject
			if r.Operator == "count" {
				r.key += "\x00" + strconv.FormatInt(max(1, r.MinEventAmount), 10)
			}
			track(*r)
			return nil
		case "state":
			binding := registry.bindings[r.Metric]
			if binding.reader == nil || binding.subject != nil && !binding.subject(r.Subject) {
				return fmt.Errorf("activity state %q subject %q: %w", r.Metric, r.Subject, ErrInvalid)
			}
			return nil
		default:
			return ErrInvalid
		}
	}
	return visit(expr, 1)
}

type stateQuery struct {
	metric  string
	subject string
}

type evaluation struct {
	ctx      context.Context
	role     model.Role
	registry *StateRegistry
	cache    map[stateQuery]int64
}

func (e *evaluation) check(expr ConditionExpr, saved map[string]aggregate) (ConditionResult, error) {
	if r := expr.Rule; r != nil {
		value, err := e.value(*r, saved[r.key])
		return ConditionResult{Operator: r.Operator, Metric: r.Metric, Subject: r.Subject, Value: value,
			Target: r.Target, Met: value >= r.Target}, err
	}
	group, all := expr.All, expr.All != nil
	if !all {
		group = expr.Any
	}
	result := ConditionResult{Met: all}
	children := make([]ConditionResult, len(group))
	for i, branch := range group {
		child, err := e.check(branch, saved)
		if err != nil {
			return ConditionResult{}, err
		}
		children[i] = child
		if all {
			result.Met = result.Met && child.Met
		} else {
			result.Met = result.Met || child.Met
		}
	}
	if all {
		result.All = children
	} else {
		result.Any = children
	}
	return result, nil
}

func (e *evaluation) value(rule Rule, saved aggregate) (int64, error) {
	switch rule.Operator {
	case "state":
		key := stateQuery{rule.Metric, rule.Subject}
		if val, ok := e.cache[key]; ok {
			return val, nil
		}
		value, err := e.registry.bindings[rule.Metric].reader(e.ctx, e.role, rule.Subject)
		if err == nil {
			if e.cache == nil {
				e.cache = make(map[stateQuery]int64)
			}
			e.cache[key] = value
		}
		return value, err
	case "distinct_days":
		return qualifiedDays(saved.Days, max(1, rule.DailyMinAmount), rule.Consecutive), nil
	default:
		return saved.Value, nil
	}
}

func businessDay(at time.Time) int64 {
	y, m, d := at.In(clock.Location()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

func qualifiedDays(days map[int64]int64, threshold int64, consecutive bool) int64 {
	var count int64
	for day, amount := range days {
		if amount < threshold {
			continue
		}
		if !consecutive {
			count++
		} else if days[day-1] < threshold {
			length := int64(1)
			for days[day+length] >= threshold {
				length++
			}
			count = max(count, length)
		}
	}
	return count
}

func addInt64(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, ErrInvalid
	}
	return a + b, nil
}
