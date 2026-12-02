package liveops

import (
	"errors"
	"path/filepath"
	"reflect"
	"sanguo-server/internal/pkg/clock"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func loadMergeTestRules(t *testing.T) *MergeRules {
	t.Helper()
	r, err := LoadMergeRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMergeSourceAndShanghaiWindows(t *testing.T) {
	r := loadMergeTestRules(t)
	at := time.Date(2026, 12, 6, 17, 45, 0, 0, time.UTC)
	request := MergeRequest{BatchID: "m-20261207", Sources: []int64{1003, 1001}, Target: 1003, ConfirmNeighborhood: true}
	got, monday, digest, err := r.normalize(request, at)
	if err != nil || !reflect.DeepEqual(got.Sources, []int64{1001, 1003}) || got.WindowMonday != "2026-12-07" || r.cityCount != 100 {
		t.Fatalf("merge normalized %+v, %v", got, err)
	}
	if monday.Add(r.from).Hour() != 1 || monday.Add(r.until).Hour() != 5 || monday.Location() != clock.Location() {
		t.Fatalf("wrong maintenance window %v–%v", monday.Add(r.from), monday.Add(r.until))
	}
	request.Sources = []int64{1001, 1003}
	if _, _, again, err := r.normalize(request, at); err != nil || again != digest {
		t.Fatalf("identical semantic sources must fingerprint identically: %v", err)
	}
	if next, _, _, err := r.normalize(request, monday.Add(r.until)); err != nil || next.WindowMonday != "2026-12-14" {
		t.Fatalf("after-close preview didn't select next Monday %+v, %v", next, err)
	}
	invalid := []MergeRequest{
		{BatchID: "m date", Sources: []int64{1001, 1002}, Target: 1001},
		{BatchID: "m", Sources: []int64{1001}, Target: 1001},
		{BatchID: "m", Sources: []int64{1001, 1002, 1003, 1004, 1005}, Target: 1001},
		{BatchID: "m", Sources: []int64{1001, 1002}, Target: 1004},
		{BatchID: "m", Sources: []int64{1001, 1001}, Target: 1001},
		{BatchID: "m", Sources: []int64{1001, 1002}, Target: 1001, WindowMonday: "2026-12-08"},
	}
	for _, row := range invalid {
		if _, _, _, err := r.normalize(row, at); !errors.Is(err, ErrMergeInvalid) {
			t.Errorf("accepted invalid request %+v: %v", row, err)
		}
	}
}

func TestMergeRoleNameSuffixAndKey(t *testing.T) {
	if got := mergeName("明月", 1002, 987654321, 0, 64); got != "明月.S1002" {
		t.Fatalf("wrong first collision suffix %s", got)
	}
	if got := mergeName("明月", 1002, 987654321, 1, 64); got != "明月.S1002.654321" {
		t.Fatalf("wrong global-id tail %s", got)
	}
	if got := mergeName("明月", 1002, 987654321, 2, 64); got != "明月.S1002.654321.1" {
		t.Fatalf("wrong residual collision suffix %s", got)
	}
	if name := mergeName(strings.Repeat("明", 70), 1002, 987654321, 1, 64); !utf8.ValidString(name) || utf8.RuneCountInString(name) != 64 || !strings.HasSuffix(name, ".S1002.654321") {
		t.Fatalf("rune-safe suffix failed: %q", name)
	}
	if mergeNameKey(" ＭＩＮＧ.Ｓ1002 ") != mergeNameKey("ming.s1002") {
		t.Fatal("merge nickname does not preserve account case/width lookup")
	}
}

func TestMergeReconciliationVerifiesConservedState(t *testing.T) {
	before := MergeSnapshot{Hot: 12, Cold: 2, Legions: 3, Members: 8, LedgerRows: 211, LedgerDelta: "10000000000000000000000000", LedgerWatermark: 803,
		Mail: 5, UnclaimedMail: 2, StackUnits: "202", Wallet: [7]string{"5", "8", "888888888888888888888888888", "11", "23", "0", "0"}}
	after := before
	after.Hot, after.Cold, after.Mail, after.UnclaimedMail = 10, 4, 8, 5
	if err := validateMergeSnapshot(before, after); err != nil {
		t.Fatalf("archival and compensation should conserve assets: %v", err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*MergeSnapshot)
	}{
		{"removed player", func(s *MergeSnapshot) { s.Cold-- }},
		{"ledger drift", func(s *MergeSnapshot) { s.LedgerDelta = "10000000000000000000000001" }},
		{"unclaimed mail lost", func(s *MergeSnapshot) { s.UnclaimedMail = 1 }},
		{"copper altered", func(s *MergeSnapshot) { s.Wallet[2] = "2" }},
		{"missing legion member", func(s *MergeSnapshot) { s.Members-- }},
	} {
		t.Run(test.name, func(t *testing.T) {
			invalid := after
			test.mutate(&invalid)
			if !errors.Is(validateMergeSnapshot(before, invalid), ErrMergeReconcile) {
				t.Fatal("drift accepted")
			}
		})
	}
}
