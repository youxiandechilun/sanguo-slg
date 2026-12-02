package battle

type statusReplayText [15]string // S01–S14

func statusTextIndex(id string) int {
	if len(id) != 3 || id[0] != 'S' || id[1] < '0' || id[1] > '1' || id[2] < '0' || id[2] > '9' {
		return 0
	}
	value := int(id[1]-'0')*10 + int(id[2]-'0')
	if value >= len(statusReplayText{}) {
		return 0
	}
	return value
}

func (r *RuleSet) prepareStatusText() {
	r.statusText = make(map[string]*statusReplayText, len(r.heroes)*2+len(r.scrolls))
	add := func(label string) {
		if label == "" || r.statusText[label] != nil {
			return
		}
		out := new(statusReplayText)
		for id := range r.statuses {
			if value := statusTextIndex(id); value != 0 {
				out[value] = label + "·" + id
			}
		}
		r.statusText[label] = out
	}
	for _, h := range r.heroes {
		add(h.PassiveName)
		add(h.UltName)
		add(h.WeaponName)
	}
	for _, scroll := range r.scrolls {
		add(scroll.Name)
	}
}

func (r *RuleSet) statusLabel(label, id string) string {
	if row := r.statusText[label]; row != nil {
		if text := row[statusTextIndex(id)]; text != "" {
			return text
		}
	}
	return label + "·" + id
}
