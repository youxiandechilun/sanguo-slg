package gamedata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidReloadRetainsLastCombatGeneration(t *testing.T) {
	dir := t.TempDir()
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "configs", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, filepath.Base(p)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := store.Battle()
	path := filepath.Join(dir, "general_skills.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = store.Reload(); err == nil {
		t.Fatal("accepted a partial bundle")
	}
	if now := store.Battle(); now != old {
		t.Fatal("failed reload replaced a live snapshot")
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = store.Reload(); err != nil {
		t.Fatal(err)
	}
	now := store.Battle()
	if now.Version != old.Version || now.Rules == old.Rules || now.Baker == old.Baker {
		t.Fatal("reload did not publish a coherent new snapshot")
	}
}
