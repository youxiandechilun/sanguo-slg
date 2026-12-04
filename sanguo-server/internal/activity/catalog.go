package activity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"sanguo-server/internal/pkg/clock"
)

const maxActivities = 256

type compiledActivity struct {
	def      Definition
	template Template
}

type listener struct {
	index int
	rule  Rule
}

type Catalog struct {
	activities []compiledActivity
	byID       map[string]int
	byMetric   map[string][]listener
	states     StateRegistry
	rules      map[string][32]byte
}

func LoadCatalog(dir string, templates *TemplateRegistry, states *StateRegistry, assets AssetValidator) (*Catalog, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "activities.json"))
	if err != nil {
		return nil, err
	}
	return parseCatalog(raw, templates, states, assets)
}

func parseCatalog(raw []byte, templates *TemplateRegistry, states *StateRegistry, assets AssetValidator) (*Catalog, error) {
	var config struct {
		Activities []Definition `json:"activities"`
	}
	if err := decodeOptions(raw, &config); err != nil {
		return nil, fmt.Errorf("decode activities.json: %w", err)
	}
	return compileCatalog(config.Activities, templates, states, assets)
}

func compileCatalog(defs []Definition, templates *TemplateRegistry, states *StateRegistry, assets AssetValidator) (*Catalog, error) {
	if len(defs) > maxActivities || defs == nil || templates == nil || states == nil || assets == nil {
		return nil, ErrInvalid
	}
	registry := StateRegistry{bindings: make(map[string]stateBinding, len(states.bindings))}
	for metric, binding := range states.bindings {
		registry.bindings[metric] = binding
	}
	out := &Catalog{
		activities: make([]compiledActivity, 0, len(defs)), byID: make(map[string]int, len(defs)),
		byMetric: make(map[string][]listener), states: registry, rules: make(map[string][32]byte, len(defs)),
	}
	for _, def := range defs {
		if err := out.add(def, templates, assets); err != nil {
			return nil, fmt.Errorf("activity %q: %w", def.ID, err)
		}
	}
	return out, nil
}

func (c *Catalog) add(def Definition, registry *TemplateRegistry, assets AssetValidator) error {
	decode := registry.decoders[def.Type]
	if _, duplicate := c.byID[def.ID]; !validKey(def.ID) || duplicate || def.Name == "" || !validSubject(def.Name) ||
		decode == nil || !def.Cycle.valid() {
		return ErrInvalid
	}
	signature, err := activityRuleDigest(def)
	if err != nil {
		return err
	}
	tpl, err := decode(def.Options, assets)
	if err != nil {
		return err
	}
	if tpl == nil {
		return ErrInvalid
	}
	index := len(c.activities)
	tracked := make(map[string]bool)
	track := func(rule Rule) {
		if !tracked[rule.key] {
			tracked[rule.key] = true
			c.byMetric[rule.Metric] = append(c.byMetric[rule.Metric], listener{index, rule})
		}
	}
	if def.Gate != nil {
		if err := compileCondition(*def.Gate, &c.states, track); err != nil {
			return fmt.Errorf("activity gate: %w", err)
		}
	}
	for i, expr := range tpl.Conditions() {
		if err := compileCondition(expr, &c.states, track); err != nil {
			return fmt.Errorf("template condition %d: %w", i, err)
		}
	}
	def.Options = nil
	c.byID[def.ID] = index
	c.rules[def.ID] = signature
	c.activities = append(c.activities, compiledActivity{def, tpl})
	return nil
}

func activityRuleDigest(def Definition) ([32]byte, error) {
	// Titles may change in place. A rule change needs its own ID and progress namespace.
	def.Name = ""
	var options any
	decoder := json.NewDecoder(bytes.NewReader(def.Options))
	decoder.UseNumber()
	if err := decoder.Decode(&options); err != nil {
		return [32]byte{}, err
	}
	canonical, err := json.Marshal(options)
	if err != nil {
		return [32]byte{}, err
	}
	def.Options = canonical
	return digestJSON(def)
}

func decodeOptions(raw json.RawMessage, dest any) error {
	if raw = bytes.TrimSpace(raw); len(raw) == 0 || raw[0] != '{' {
		return ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return ErrInvalid
	}
	return nil
}

func (c Cycle) valid() bool {
	bounded := c.StartAt != nil && c.EndAt != nil && c.EndAt.After(*c.StartAt)
	switch c.Type {
	case "open_days":
		return c.StartDay >= 1 && c.EndDay >= c.StartDay && c.EndDay <= 36500 && c.StartAt == nil && c.EndAt == nil
	case "daily", "weekly", "fixed":
		return c.StartDay == 0 && c.EndDay == 0 &&
			(bounded || c.Type != "fixed" && c.StartAt == nil && c.EndAt == nil)
	default:
		return false
	}
}

func (c Cycle) bounds(at, opened time.Time) (time.Time, time.Time, bool) {
	var start, end time.Time
	switch c.Type {
	case "daily":
		start = clock.DayStart(at)
		end = start.AddDate(0, 0, 1)
	case "weekly":
		start = clock.WeekStart(at)
		end = start.AddDate(0, 0, 7)
	case "open_days":
		if opened.IsZero() {
			return start, end, false
		}
		origin := clock.DayStart(opened)
		start, end = origin.AddDate(0, 0, c.StartDay-1), origin.AddDate(0, 0, c.EndDay)
		if start.Before(opened) {
			start = opened
		}
	case "fixed":
		start, end = *c.StartAt, *c.EndAt
	}
	if c.StartAt != nil && c.StartAt.After(start) {
		start = *c.StartAt
	}
	if c.EndAt != nil && c.EndAt.Before(end) {
		end = *c.EndAt
	}
	return start, end, !at.Before(start) && at.Before(end)
}

func (c Cycle) window(at, opened time.Time) (Window, bool) {
	start, end, open := c.bounds(at, opened)
	if !open {
		return Window{}, false
	}
	var key string
	switch c.Type {
	case "daily":
		key = "daily:" + clock.DayStart(at).Format("20060102")
	case "weekly":
		key = "weekly:" + clock.WeekStart(at).Format("20060102")
	case "open_days":
		key = "open_days:" + start.In(clock.Location()).Format("20060102") + ":" + end.Format("20060102")
	case "fixed":
		key = "fixed:" + start.UTC().Format(time.RFC3339Nano) + ":" + end.UTC().Format(time.RFC3339Nano)
	}
	return Window{Key: key, Start: start.UTC(), End: end.UTC()}, true
}

func (c Cycle) sameOpenCycle(at, now, opened time.Time) bool {
	start, _, open := c.bounds(at, opened)
	if !open {
		return false
	}
	current, _, open := c.bounds(now, opened)
	return open && start.Equal(current)
}

func sortedStateKeys[V any](entries map[stateKey]V) []stateKey {
	keys := make([]stateKey, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b stateKey) int {
		if a.ActivityID < b.ActivityID || a.ActivityID == b.ActivityID && a.CycleKey < b.CycleKey {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	return keys
}
