package recruit

import (
	"errors"
	"path/filepath"
	"testing"
)

func loadTestRules(t *testing.T) *Rules {
	t.Helper()
	rules, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestQualityBoundariesAndPity(t *testing.T) {
	rules := loadTestRules(t)
	tests := []struct {
		name string
		hall HallID
		roll int
		pity Pity
		want quality
	}{
		{"normal first", NormalHall, 1, Pity{}, white},
		{"normal last white", NormalHall, 5000, Pity{}, white},
		{"normal first green", NormalHall, 5001, Pity{}, green},
		{"normal last green", NormalHall, 8800, Pity{}, green},
		{"normal first blue", NormalHall, 8801, Pity{}, blue},
		{"normal final", NormalHall, 10000, Pity{}, blue},
		{"normal before guarantee", NormalHall, 1, Pity{Blue: 8}, white},
		{"normal guarantee", NormalHall, 1, Pity{Blue: 9}, blue},
		{"advanced first", AdvancedHall, 1, Pity{}, green},
		{"advanced last green", AdvancedHall, 3500, Pity{}, green},
		{"advanced first blue", AdvancedHall, 3501, Pity{}, blue},
		{"advanced last blue", AdvancedHall, 8370, Pity{}, blue},
		{"advanced first purple", AdvancedHall, 8371, Pity{}, purple},
		{"advanced last purple", AdvancedHall, 9970, Pity{}, purple},
		{"advanced first red", AdvancedHall, 9971, Pity{}, red},
		{"advanced final", AdvancedHall, 10000, Pity{}, red},
		{"advanced purple guarantee", AdvancedHall, 1, Pity{Purple: 9, Red: 198}, purple},
		{"advanced red and purple guarantee", AdvancedHall, 1, Pity{Purple: 9, Red: 199}, red},
		{"natural red beats purple guarantee", AdvancedHall, 10000, Pity{Purple: 9}, red},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, forced := rules.halls[tt.hall].selectQuality(tt.roll, tt.pity)
			base, _ := rules.halls[tt.hall].selectQuality(tt.roll, Pity{})
			if got != tt.want {
				t.Fatalf("quality = %q, want %q", qualities[got], qualities[tt.want])
			}
			if forced != (tt.want > base) {
				t.Fatalf("forced = %t for baseline %q and final %q", forced, qualities[base], qualities[tt.want])
			}
		})
	}
	adv := rules.halls[AdvancedHall]
	pity := Pity{Purple: 9, Red: 198}
	first, _ := adv.selectQuality(1, pity)
	advancePity(&pity, adv, first)
	if pity != (Pity{Red: 199}) {
		t.Fatalf("purple must reset its own counter only, got %+v", pity)
	}
	second, _ := adv.selectQuality(1, pity)
	advancePity(&pity, adv, second)
	if pity != (Pity{}) {
		t.Fatalf("red must reset both counters, got %+v", pity)
	}
	if len(rules.pool[gold]) != 0 {
		t.Fatal("exclusive gold generals must never be eligible in a recruit hall")
	}
}

func TestPaymentRules(t *testing.T) {
	rules := loadTestRules(t)
	tests := []struct {
		hall    HallID
		count   int
		payment Payment
		trigger string
		want    Cost
	}{
		{NormalHall, 1, PayFree, FirstSingle, Cost{}},
		{NormalHall, 10, PayToken, GuidedTen, Cost{Asset: "normal_recruit_token", Amount: 10}},
		{NormalHall, 1, PayCopper, "", Cost{Asset: "copper", Amount: 50000}},
		{NormalHall, 10, PayCopper, "", Cost{Asset: "copper", Amount: 500000}},
		{AdvancedHall, 10, PayToken, "", Cost{Asset: "advanced_recruit_token", Amount: 10}},
		{AdvancedHall, 1, PayGold, "", Cost{Asset: "gold", Amount: 300}},
		{AdvancedHall, 10, PayGold, "", Cost{Asset: "gold", Amount: 2800}},
	}
	for _, tt := range tests {
		req := DrawRequest{RequestID: "terms", HallID: tt.hall, DrawCount: tt.count, PaymentMethod: tt.payment, TutorialTrigger: tt.trigger}
		if _, _, got, err := rules.drawTerms(req); err != nil || got != tt.want {
			t.Errorf("drawTerms(%+v) = %+v, %v; want %+v", req, got, err, tt.want)
		}
	}
	invalid := []DrawRequest{
		{RequestID: "terms", HallID: NormalHall, DrawCount: 1, PaymentMethod: PayFree},
		{RequestID: "terms", HallID: NormalHall, DrawCount: 2, PaymentMethod: PayToken},
		{RequestID: "terms", HallID: NormalHall, DrawCount: 10, PaymentMethod: PayGold},
		{RequestID: "terms", HallID: AdvancedHall, DrawCount: 10, PaymentMethod: PayCopper},
		{RequestID: "terms", HallID: NormalHall, DrawCount: 10, PaymentMethod: PayCopper, TutorialTrigger: GuidedTen},
		{RequestID: "terms", HallID: AdvancedHall, DrawCount: 1, PaymentMethod: PayFree, TutorialTrigger: FirstSingle},
	}
	for _, req := range invalid {
		if _, _, _, err := rules.drawTerms(req); !errors.Is(err, ErrInvalid) {
			t.Errorf("drawTerms(%+v) = %v, want ErrInvalid", req, err)
		}
	}
}
