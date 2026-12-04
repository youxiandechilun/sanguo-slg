package liveops

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
	"sanguo-server/internal/pkg/clock"
)

type MergeRules struct {
	Min      int      `json:"min_sources"`
	Max      int      `json:"max_sources"`
	MaxDAU   int64    `json:"candidate_max_7d_mean_dau"`
	Weekday  int      `json:"weekday"`
	Start    string   `json:"start"`
	Deadline string   `json:"deadline"`
	Items    []string `json:"rename_items"`
	Archive  struct {
		OfflineDays int   `json:"offline_days_min"`
		Level       int   `json:"account_level_max"`
		Paid        int64 `json:"rmb_total_max"`
		NoLegion    bool  `json:"legion_absent"`
	} `json:"archive_all_of"`
	PostMergeCapacity int `json:"-"`
	from, until       time.Duration
	cityCount         int
	configVersion     string
}

func LoadMergeRules(dir string) (*MergeRules, error) {
	var file struct {
		Merge  MergeRules `json:"merge"`
		Legion struct {
			Capacity int `json:"post_merge_capacity"`
		} `json:"legion"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "legion_operations.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	r := file.Merge
	if r.Min < 2 || r.Min > r.Max || r.Max > 4 || r.MaxDAU <= 0 || r.Weekday != 1 || r.Archive.OfflineDays <= 0 || r.Archive.Level <= 0 || r.Archive.Paid != 0 || !r.Archive.NoLegion || file.Legion.Capacity < 1 || len(r.Items) != 2 || r.Items[0] == "" || r.Items[1] == "" {
		return nil, fmt.Errorf("invalid authored merge rules: %w", ErrMergeInvalid)
	}
	parse := func(s string) (time.Duration, error) {
		at, err := time.Parse("15:04", s)
		if err != nil {
			return 0, err
		}
		return time.Duration(at.Hour())*time.Hour + time.Duration(at.Minute())*time.Minute, nil
	}
	r.from, err = parse(r.Start)
	if err != nil {
		return nil, err
	}
	r.until, err = parse(r.Deadline)
	if err != nil {
		return nil, err
	}
	if r.from >= r.until {
		return nil, ErrMergeInvalid
	}
	r.PostMergeCapacity = file.Legion.Capacity
	cityData, err := os.ReadFile(filepath.Join(dir, "cities_sheji.json"))
	if err != nil {
		return nil, err
	}
	var cityRows []struct{ Count int }
	if err := json.Unmarshal(cityData, &cityRows); err != nil {
		return nil, err
	}
	for _, group := range cityRows {
		if group.Count <= 0 {
			return nil, ErrMergeInvalid
		}
		r.cityCount += group.Count
	}
	if r.cityCount == 0 {
		return nil, ErrMergeInvalid
	}
	rulesDigest, cityDigest := sha256.Sum256(data), sha256.Sum256(cityData)
	digest := sha256.New()
	_, _ = digest.Write(rulesDigest[:])
	_, _ = digest.Write(cityDigest[:])
	r.configVersion = fmt.Sprintf("%x", digest.Sum(nil))
	return &r, nil
}

func mergeKey(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func (r *MergeRules) normalize(req MergeRequest, at time.Time) (MergeRequest, time.Time, [32]byte, error) {
	var zero [32]byte
	if !mergeKey(req.BatchID) || len(req.Sources) < r.Min || len(req.Sources) > r.Max || req.Target <= 0 {
		return req, time.Time{}, zero, ErrMergeInvalid
	}
	ids := slices.Clone(req.Sources)
	slices.Sort(ids)
	if ids[0] <= 0 || !slices.Contains(ids, req.Target) || len(slices.Compact(slices.Clone(ids))) != len(ids) {
		return req, time.Time{}, zero, ErrMergeInvalid
	}
	req.Sources = ids
	monday := clock.WeekStart(at)
	if req.WindowMonday != "" {
		var err error
		monday, err = time.ParseInLocation(time.DateOnly, req.WindowMonday, clock.Location())
		if err != nil || monday.Weekday() != time.Monday {
			return req, time.Time{}, zero, ErrMergeInvalid
		}
	} else if !at.Before(monday.Add(r.until)) {
		monday = monday.AddDate(0, 0, 7)
	}
	req.WindowMonday = monday.Format(time.DateOnly)
	body, err := json.Marshal(req)
	if err != nil {
		return req, time.Time{}, zero, err
	}
	return req, monday, sha256.Sum256(body), nil
}

func mergeDay(t time.Time) int {
	y, m, d := t.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}

func mergeNameKey(display string) string {
	return norm.NFC.String(cases.Fold().String(strings.TrimSpace(width.Fold.String(display))))
}

// Server moves preserve the oldest original name. The suffix is deterministic with byte-safe rune truncation.
func mergeName(base string, origin, id int64, attempt, cap int) string {
	suffix := ".S" + strconv.FormatInt(origin, 10)
	if attempt > 0 {
		const tailModulus = 1000000
		suffix += "." + strconv.FormatInt(id%tailModulus, 10)
	}
	if attempt > 1 {
		suffix += "." + strconv.Itoa(attempt-1)
	}
	runes := []rune(base)
	trim := max(0, cap-len([]rune(suffix)))
	if len(runes) > trim {
		runes = runes[:trim]
	}
	return string(runes) + suffix
}
