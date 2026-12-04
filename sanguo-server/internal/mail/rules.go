package mail

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type Rules struct{ retention time.Duration }

func LoadRules(directory string) (Rules, error) {
	const filename = "account_home.json"
	raw, err := os.ReadFile(filepath.Join(directory, filename))
	if err != nil {
		return Rules{}, fmt.Errorf("mail: read %s: %w", filename, err)
	}
	var input struct {
		Mail struct {
			RetentionDays int64      `json:"retention_days"`
			Categories    []Category `json:"categories"`
		} `json:"mail"`
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return Rules{}, fmt.Errorf("mail: decode %s: %w", filename, err)
	}
	days := input.Mail.RetentionDays
	if days <= 0 || days > math.MaxInt64/int64(24*time.Hour) {
		return Rules{}, fmt.Errorf("mail: invalid retention_days %d", days)
	}
	categories := input.Mail.Categories
	slices.Sort(categories)
	if !slices.Equal(categories, []Category{CategoryMerge, CategoryPurchase, CategoryRankReward, CategorySocial, CategorySystem}) {
		return Rules{}, fmt.Errorf("mail: invalid categories %v", categories)
	}
	return Rules{retention: time.Duration(days) * 24 * time.Hour}, nil
}
