package liveops

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

type commercialVIP struct {
	VIP     int                        `json:"vip"`
	RMB     int64                      `json:"rmb"`
	Stamina int                        `json:"stamina_buys"`
	Quick   int                        `json:"quick_afk"`
	Dungeon int                        `json:"dungeon_buys"`
	AFK     float64                    `json:"afk_bonus"`
	Unlocks map[string]json.RawMessage `json:"unlocks,omitempty"`
	Free    []inventory.Delta          `json:"free_once,omitempty"`
	Offer   struct {
		Currency string
		Price    int64
		Limit    int64
		Period   string
		Grants   []inventory.Delta
	} `json:"vip_offer,omitempty"`
}

type firstPay struct {
	Tier   int
	RMB    int64
	Grants []inventory.Delta
	Days   []struct {
		Day    int
		Grants []inventory.Delta
	} `json:"followup_days"`
}

type commercialProduct struct {
	ID           string            `json:"sku_id"`
	Name         string            `json:"name"`
	Price        int64             `json:"price_fen"`
	Period       string            `json:"purchase_period"`
	Limit        int64             `json:"purchase_limit"`
	Day          int               `json:"server_day"`
	Days         int               `json:"days"`
	Track        string            `json:"track"`
	Prerequisite string            `json:"prerequisite_sku"`
	Excludes     []string          `json:"excludes_same_day_skus"`
	Grants       []inventory.Delta `json:"grants,omitempty"`
	Immediate    []inventory.Delta `json:"on_purchase,omitempty"`
	Daily        []inventory.Delta `json:"daily,omitempty"`
	Effect       struct {
		CityBP int64 `json:"city_resources_bp"`
	} `json:"active_effect"`
	Fund []struct {
		Level  int `json:"account_level"`
		Grants []inventory.Delta
	} `json:"milestones"`
}

type passLevel struct {
	Level         int
	Free, Premium []inventory.Delta
	Plus          []inventory.Delta `json:"plus_extra"`
}

type commercialSpec struct {
	Conversion int64           `json:"rmb_to_dragon_jade"`
	VIP        []commercialVIP `json:"vip_levels"`
	First      []firstPay      `json:"first_recharge_tiers"`
	Products   []commercialProduct
	Special    []struct {
		ID     string
		MinVIP int `json:"min_vip"`
		commercialOffer
	} `json:"vip_special_offers"`
	Pass struct {
		Days     int
		ExpPoint int64 `json:"exp_per_active_point"`
		Max      int   `json:"max_level"`
		ExpLevel int64 `json:"exp_per_level"`
		Levels   []passLevel
	} `json:"pass_rules"`
}

type commercialOffer struct {
	ID     string            `json:"offer_id"`
	Price  []inventory.Delta `json:"price"`
	Grants []inventory.Delta `json:"grants"`
	Period string            `json:"period"`
	Limit  int64             `json:"limit"`
	Day    int               `json:"min_server_day"`
	VIP    int               `json:"-"`
}

type commercialStore struct {
	ID     string `json:"shop_id"`
	Name   string
	MinVIP int `json:"min_vip"`
	Offers []commercialOffer
}

type commercialItem struct {
	ID            string `json:"item_id"`
	Kind, Quality string
	General       int `json:"general_id"`
}

type CommercialRules struct {
	spec     commercialSpec
	products map[string]commercialProduct
	stores   []commercialStore
	offers   map[string]commercialOffer
	items    map[string]commercialItem
	event    rechargeSpec
}

func readCommercial(dir, name string, target any) error {
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func LoadCommercialRules(dir string) (*CommercialRules, error) {
	r := &CommercialRules{products: make(map[string]commercialProduct), offers: make(map[string]commercialOffer), items: make(map[string]commercialItem)}
	var shops struct{ Shops []commercialStore }
	var items struct{ Items []commercialItem }
	for _, table := range []struct {
		name  string
		value any
	}{
		{"vip_commercial", &r.spec}, {"shops", &shops}, {"items", &items}, {"liveops_events", &r.event},
	} {
		if err := readCommercial(dir, table.name, table.value); err != nil {
			return nil, err
		}
	}
	for _, row := range items.Items {
		r.items[row.ID] = row
	}
	if r.spec.Conversion <= 0 || r.spec.Conversion > 100 || len(r.spec.VIP) < 1 || r.spec.Pass.Days <= 0 || r.spec.Pass.ExpPoint <= 0 ||
		r.spec.Pass.ExpLevel <= 0 || r.spec.Pass.Max != len(r.spec.Pass.Levels) {
		return nil, fmt.Errorf("invalid commercial configuration")
	}
	for i, row := range r.spec.VIP {
		if row.VIP != i || row.RMB < 0 || i > 0 && row.RMB <= r.spec.VIP[i-1].RMB {
			return nil, fmt.Errorf("invalid VIP tier %d", i)
		}
		if err := r.validateAssets(row.Free, false); err != nil {
			return nil, err
		}
	}
	for _, p := range r.spec.Products {
		if p.ID == "" || p.Price <= 0 || r.products[p.ID].ID != "" {
			return nil, fmt.Errorf("invalid product %q", p.ID)
		}
		for _, rows := range [][]inventory.Delta{p.Grants, p.Immediate, p.Daily} {
			if err := r.validateAssets(rows, false); err != nil {
				return nil, err
			}
		}
		r.products[p.ID] = p
	}
	for i, row := range r.spec.First {
		if row.Tier != i+1 || row.RMB <= 0 {
			return nil, fmt.Errorf("invalid first recharge %d", i)
		}
		if err := r.validateAssets(row.Grants, false); err != nil {
			return nil, err
		}
	}
	for i, row := range r.spec.Pass.Levels {
		if row.Level != i+1 {
			return nil, fmt.Errorf("invalid pass level %d", i+1)
		}
		for _, grants := range [][]inventory.Delta{row.Free, row.Premium, row.Plus} {
			if err := r.validateAssets(grants, false); err != nil {
				return nil, err
			}
		}
	}
	for _, row := range shops.Shops {
		for _, offer := range row.Offers {
			offer.VIP = row.MinVIP
			if err := r.registerOffer(offer); err != nil {
				return nil, err
			}
		}
		r.stores = append(r.stores, row)
	}
	vipStore := commercialStore{ID: "vip", Name: "贵族尊享"}
	for _, row := range r.spec.VIP {
		if row.VIP == 0 {
			continue
		}
		id := "vip_" + strconv.Itoa(row.VIP)
		o := commercialOffer{ID: id, VIP: row.VIP, Price: []inventory.Delta{{Asset: row.Offer.Currency, Amount: row.Offer.Price}},
			Grants: row.Offer.Grants, Period: row.Offer.Period, Limit: row.Offer.Limit}
		if err := r.registerOffer(o); err != nil {
			return nil, err
		}
		vipStore.Offers = append(vipStore.Offers, o)
	}
	for _, row := range r.spec.Special {
		o := row.commercialOffer
		o.ID, o.VIP = row.ID, row.MinVIP
		if err := r.registerOffer(o); err != nil {
			return nil, err
		}
		vipStore.Offers = append(vipStore.Offers, o)
	}
	r.stores = append(r.stores, vipStore)
	if err := r.validateEvents(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *CommercialRules) registerOffer(o commercialOffer) error {
	if o.ID == "" || r.offers[o.ID].ID != "" || o.Limit <= 0 || len(o.Price) == 0 || len(o.Grants) == 0 || len(o.ID) > 64 ||
		!slices.Contains([]string{"day", "week", "month", "lifetime"}, o.Period) {
		return fmt.Errorf("invalid commercial offer %q", o.ID)
	}
	for _, rows := range [][]inventory.Delta{o.Price, o.Grants} {
		if err := r.validateAssets(rows, false); err != nil {
			return err
		}
	}
	r.offers[o.ID] = o
	return nil
}

func (r *CommercialRules) validateAssets(rows []inventory.Delta, goldGeneral bool) error {
	for _, row := range rows {
		item := r.items[row.Asset]
		if item.ID == "" || row.Amount <= 0 || !goldGeneral && (item.Kind == "general" && item.Quality == "gold" ||
			row.Asset == "gold_general_choice" || row.Asset == "launch_gold_choice") {
			return fmt.Errorf("invalid commercial asset %q", row.Asset)
		}
	}
	return nil
}

func (r *CommercialRules) vipFor(netFen int64) int {
	for i := len(r.spec.VIP) - 1; i > 0; i-- {
		if r.spec.VIP[i].RMB <= netFen/100 {
			return i
		}
	}
	return 0
}

func (r *CommercialRules) perks(rank int) commercialVIP {
	rank = min(max(0, rank), len(r.spec.VIP)-1)
	v := r.spec.VIP[rank]
	v.Unlocks = make(map[string]json.RawMessage)
	for _, row := range r.spec.VIP[:rank+1] {
		for key, value := range row.Unlocks {
			previous := v.Unlocks[key]
			if len(previous) > 0 {
				a, b := string(previous), string(value)
				if a == "true" && b == "false" {
					continue
				}
				x, xe := strconv.ParseInt(a, 10, 64)
				y, ye := strconv.ParseInt(b, 10, 64)
				if xe == nil && ye == nil {
					cooldown := strings.HasSuffix(key, "_sec") || strings.HasSuffix(key, "_seconds")
					if cooldown && x <= y || !cooldown && x >= y {
						continue
					}
				}
			}
			v.Unlocks[key] = value
		}
	}
	return v
}

func commerceDay(t time.Time) string { return t.In(clock.Location()).Format("20060102") }
func commerceWeek(t time.Time) time.Time {
	d := clock.DayStart(t)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}
func openDay(opened, now time.Time) int {
	return 1 + int(clock.DayStart(now).Sub(clock.DayStart(opened))/(24*time.Hour))
}

func passWindow(opened, now time.Time, days int) (time.Time, time.Time, error) {
	d := openDay(opened, now)
	if d <= 0 || days <= 0 {
		return time.Time{}, time.Time{}, ErrCommercialLocked
	}
	start := clock.DayStart(opened).AddDate(0, 0, ((d-1)/days)*days)
	return start, start.AddDate(0, 0, days), nil
}

func purchasePeriod(kind string, opened, now time.Time, passDays int) (string, error) {
	switch kind {
	case "none", "lifetime":
		return kind, nil
	case "day":
		return "day:" + commerceDay(now), nil
	case "week":
		return "week:" + commerceDay(commerceWeek(now)), nil
	case "month":
		return "month:" + now.In(clock.Location()).Format("200601"), nil
	case "opening_day":
		return "opening:" + commerceDay(now), nil
	case "season":
		start, _, err := passWindow(opened, now, passDays)
		if err != nil {
			return "", err
		}
		return "pass:" + commerceDay(start), nil
	case "stack_days":
		return "cards", nil
	default:
		return "", ErrCommercialInvalid
	}
}
