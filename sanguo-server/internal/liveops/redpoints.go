package liveops

import (
	"fmt"
	"slices"
)

type RedPointLeaf struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type RedPointGroup struct {
	ID       string         `json:"id"`
	Count    int            `json:"count"`
	Children []RedPointLeaf `json:"children"`
}

type RedPointStatus struct {
	Version int64           `json:"version"`
	Groups  []RedPointGroup `json:"groups"`
}

type redPointCatalog struct {
	Groups  []RedPointGroup
	Allowed map[string]bool
}

type taskRedState struct {
	Version           int64            `json:"version"`
	External          map[string]int   `json:"external"`
	ExternalAt        map[string]int64 `json:"external_at"`
	SourceChecked     map[string]int64 `json:"source_checked,omitempty"`
	SourceServer      int64            `json:"source_server,omitempty"`
	Ready             map[string]bool  `json:"ready"`
	OpeningReady      [8]int           `json:"opening_ready"`
	AchievementsReady int              `json:"achievements_ready"`
	DailyChests       int              `json:"daily_chests"`
	LiveOpsClaims     int              `json:"liveops_claim"`
}

func loadRedPointCatalog(dir string) (redPointCatalog, error) {
	var home struct {
		UI struct{ Groups map[string][]string } `json:"ui"`
	}
	out := redPointCatalog{Allowed: make(map[string]bool)}
	if err := readTaskJSON(dir, "account_home", &home); err != nil {
		return out, err
	}
	ordered := make([]string, 0, len(home.UI.Groups))
	for id := range home.UI.Groups {
		ordered = append(ordered, id)
	}
	slices.Sort(ordered)
	for _, id := range ordered {
		group := RedPointGroup{ID: id, Children: make([]RedPointLeaf, 0, len(home.UI.Groups[id]))}
		for _, key := range home.UI.Groups[id] {
			if key == "" || out.Allowed[key] {
				return redPointCatalog{}, fmt.Errorf("duplicate or invalid red point %q", key)
			}
			out.Allowed[key] = true
			group.Children = append(group.Children, RedPointLeaf{Key: key})
		}
		out.Groups = append(out.Groups, group)
	}
	if !out.Allowed["daily_chests"] || !out.Allowed["liveops_claim"] {
		return redPointCatalog{}, fmt.Errorf("missing task red point keys")
	}
	return out, nil
}

func (r *TaskRules) goalBadges(p *taskProfile, metric TaskMetric) {
	for _, row := range r.openByMetric[metric] {
		ready := !p.Claimed[row.ID] && p.Opening[metric] >= row.Target
		if ready != p.Dots.Ready[row.ID] {
			p.Dots.OpeningReady[row.OpensDay] += p.Dots.setReady(row.ID, ready)
		}
	}
	for _, row := range r.achByMetric[metric] {
		ready := !p.Claimed[row.ID] && p.Life[metric] >= row.Target
		if ready != p.Dots.Ready[row.ID] {
			p.Dots.AchievementsReady += p.Dots.setReady(row.ID, ready)
		}
	}
}

func (r *taskRedState) setReady(key string, ready bool) int {
	if ready {
		r.Ready[key] = true
		return 1
	}
	delete(r.Ready, key)
	return -1
}

func (r *TaskRules) refreshBadges(p *taskProfile, d taskDaily, openingDay int, externalChanged bool) {
	daily := 0
	for _, reward := range r.Chests {
		if d.Points >= reward.Points && !d.Claimed[taskNumber(reward.Points)] {
			daily++
		}
	}
	claims := p.Dots.AchievementsReady
	if !p.Closed && openingDay > 0 && openingDay < r.OpeningWindow.EndDay {
		for day := 1; day <= min(openingDay, r.OpeningWindow.UnlockDays); day++ {
			claims += p.Dots.OpeningReady[day]
		}
		for _, reward := range r.Milestones {
			if p.OpeningCount >= reward.Completed && !p.Claimed[openingPrizeKey(reward.Completed)] {
				claims++
			}
		}
	}
	if daily != p.Dots.DailyChests || claims != p.Dots.LiveOpsClaims || externalChanged {
		p.Dots.Version++
	}
	p.Dots.DailyChests, p.Dots.LiveOpsClaims = daily, claims
}

func (r redPointCatalog) view(state taskRedState) RedPointStatus {
	out := RedPointStatus{Version: state.Version, Groups: make([]RedPointGroup, 0, len(r.Groups))}
	for _, group := range r.Groups {
		group.Children = slices.Clone(group.Children)
		for i := range group.Children {
			leaf := &group.Children[i]
			switch leaf.Key {
			case "daily_chests":
				leaf.Count = state.DailyChests
			case "liveops_claim":
				leaf.Count = state.LiveOpsClaims
			default:
				leaf.Count = state.External[leaf.Key]
			}
			group.Count += leaf.Count
		}
		out.Groups = append(out.Groups, group)
	}
	return out
}
