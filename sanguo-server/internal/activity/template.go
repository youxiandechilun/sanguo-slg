package activity

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

// Each configured activity owns a read-only template instance. Mutable per-role
// data is available only through the transaction's Run.
type Template interface {
	Conditions() []ConditionExpr
	View(*Run) (TemplateView, error)
	Execute(*Run, Command) (TemplateResult, error)
}

type AssetValidator func(string) bool

type TemplateDecoder func(json.RawMessage, AssetValidator) (Template, error)

type TemplateRegistry struct {
	decoders map[string]TemplateDecoder
}

func (r *TemplateRegistry) Register(name string, decode TemplateDecoder) error {
	if !validKey(name) || decode == nil || r.decoders[name] != nil {
		return fmt.Errorf("register activity template %q: %w", name, ErrInvalid)
	}
	if r.decoders == nil {
		r.decoders = make(map[string]TemplateDecoder)
	}
	r.decoders[name] = decode
	return nil
}

type TemplateView struct {
	ClaimableCount int
	Data           any
}

type TemplateResult struct {
	Data   any
	Grants []inventory.Delta
	Costs  []inventory.Delta
	Facts  []model.ActivityFact
}

type Run struct {
	Now        time.Time
	CycleStart time.Time
	state      *playerState
	eval       *evaluation
	random     func(int64) (int64, error)
}

func (r *Run) Load(dst any) error {
	if len(r.state.Data) == 0 {
		return nil
	}
	return json.Unmarshal(r.state.Data, dst)
}

func (r *Run) Save(value any) error {
	raw, err := json.Marshal(value)
	if err == nil {
		r.state.Data = raw
	}
	return err
}

func (r *Run) Check(expr ConditionExpr) (ConditionResult, error) {
	return r.eval.check(expr, r.state.Aggregates)
}

func (r *Run) Random(upper int64) (int64, error) {
	if upper <= 0 {
		return 0, ErrInvalid
	}
	value, err := r.random(upper)
	if err == nil && (value < 0 || value >= upper) {
		err = ErrInvalid
	}
	return value, err
}

func randomIndex(upper int64) (int64, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(upper))
	if err != nil {
		return 0, err
	}
	return value.Int64(), nil
}
