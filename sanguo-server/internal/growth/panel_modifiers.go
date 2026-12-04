package growth

import "slices"

type panelModifier struct {
	key   string
	value float64
}

// Most panels carry only a few context-specific effects. Keep those in the
// accumulator and materialize the caller-owned map only at the output boundary.
type panelModifiers struct {
	inline [8]panelModifier
	count  int
	spill  values
}

func (m *panelModifiers) add(key string, value float64) {
	if m.spill != nil {
		m.spill[key] += value
		return
	}
	for i := range m.count {
		if m.inline[i].key == key {
			m.inline[i].value += value
			return
		}
	}
	if m.count < len(m.inline) {
		m.inline[m.count] = panelModifier{key, value}
		m.count++
		return
	}
	m.spill = m.toMap()
	m.count = 0
	m.spill[key] = value
}

func (m *panelModifiers) empty() bool { return m.count == 0 && len(m.spill) == 0 }

func (m *panelModifiers) get(key string) float64 {
	if m.spill != nil {
		return m.spill[key]
	}
	for _, entry := range m.inline[:m.count] {
		if entry.key == key {
			return entry.value
		}
	}
	return 0
}

func (m *panelModifiers) remove(key string) {
	if m.spill != nil {
		delete(m.spill, key)
		return
	}
	for i := range m.count {
		if m.inline[i].key == key {
			m.count--
			m.inline[i] = m.inline[m.count]
			return
		}
	}
}

func (m *panelModifiers) keys(out []string) []string {
	if m.spill != nil {
		return sortedInto(out, m.spill)
	}
	for _, entry := range m.inline[:m.count] {
		out = append(out, entry.key)
	}
	slices.Sort(out)
	return out
}

func (m *panelModifiers) toMap() values {
	if m.spill != nil {
		if len(m.spill) == 0 {
			return nil
		}
		return m.spill
	}
	if m.count == 0 {
		return nil
	}
	out := make(values, m.count)
	for _, entry := range m.inline[:m.count] {
		out[entry.key] = entry.value
	}
	return out
}
