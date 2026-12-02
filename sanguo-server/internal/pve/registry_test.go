package pve

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
)

type registryAccount struct{ AccountProgress }

func (registryAccount) Progress(_ context.Context, role model.Role) (account.State, error) {
	return account.State{RoleCard: account.RoleCard{Role: role, Level: 10}}, nil
}

type registryReceiptKey struct {
	origin, role int64
	request      string
}

type registryRepository struct {
	StateStore
	sync.Mutex
	receipts map[registryReceiptKey]Receipt
}

func (r *registryRepository) Transact(ctx context.Context, _ model.Role, act func(context.Context) error) error {
	r.Lock()
	defer r.Unlock()
	return act(ctx)
}

func (r *registryRepository) FindReceipt(_ context.Context, role model.Role, key string) (Receipt, bool, error) {
	value, ok := r.receipts[registryReceiptKey{role.OriginServerID, role.RoleID, key}]
	return value, ok, nil
}

func (r *registryRepository) SaveReceipt(_ context.Context, role model.Role, key string, value Receipt) error {
	r.receipts[registryReceiptKey{role.OriginServerID, role.RoleID, key}] = value
	return nil
}

type registryMode struct {
	id                 string
	settlements, reads int
}

func (m *registryMode) ID() string { return m.id }

func (m *registryMode) ReadOnly(action string) bool { return action == "status" }

func (m *registryMode) Validate(_ context.Context, _ Player, cmd Command) error {
	if cmd.Action != "status" && cmd.Action != "first" {
		return ErrInvalid
	}
	return nil
}

func (*registryMode) BuildEncounter(context.Context, Player, Command) (*Encounter, error) {
	return nil, nil
}

func (m *registryMode) SettleRewards(_ context.Context, _ Player, cmd Command, _ *Outcome) (Result, error) {
	if cmd.Action == "status" {
		m.reads++
	} else {
		m.settlements++
	}
	return ResultData(cmd.Stage)
}

func TestRegistryDoesNotRepeatSettlementAcrossRetries(t *testing.T) {
	repo := &registryRepository{receipts: map[registryReceiptKey]Receipt{}}
	first, next := &registryMode{id: "fixture"}, &registryMode{id: "other"}
	if _, err := NewService(repo, registryAccount{}, nil, time.Now, first, first); err == nil {
		t.Fatal("duplicate mode was registered")
	}
	svc, err := NewService(repo, registryAccount{}, nil, time.Now, first, next)
	if err != nil {
		t.Fatal(err)
	}
	role := model.Role{ServerID: 1001, OriginServerID: 1002, RoleID: 11}
	cmd := Command{Mode: first.ID(), Action: "first", RequestID: "once", Stage: 8}
	var group sync.WaitGroup
	for n := 0; n < 8; n++ {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := svc.Execute(context.Background(), role, cmd)
			if err != nil || string(result.Data) != "8" {
				t.Errorf("settlement: %s %v", result.Data, err)
			}
		}()
	}
	group.Wait()
	if first.settlements != 1 {
		t.Fatalf("duplicate settlements %d", first.settlements)
	}
	cmd.Mode = next.ID()
	if _, err = svc.Execute(context.Background(), role, cmd); !errors.Is(err, ErrConflict) {
		t.Fatalf("cross-mode request key: %v", err)
	}
	for n := 0; n < 2; n++ {
		if _, err = svc.Execute(context.Background(), role, Command{Mode: first.ID(), Action: "status"}); err != nil {
			t.Fatal(err)
		}
	}
	if first.reads != 2 || len(repo.receipts) != 1 {
		t.Fatal("status accidentally reused write receipts")
	}
}
