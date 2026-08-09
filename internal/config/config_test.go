package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "cfg"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func ensureDir(t *testing.T, dir string) error {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return nil
}

func TestDefaultContextNeedsNoState(t *testing.T) {
	store := newTestStore(t)
	active, err := store.ActiveContext()
	if err != nil {
		t.Fatal(err)
	}
	if active != DefaultContext {
		t.Fatalf("expected default context, got %q", active)
	}
	names, err := store.ListContexts()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != DefaultContext {
		t.Fatalf("expected only default context, got %#v", names)
	}
}

func TestContextScopedStoresAreIsolated(t *testing.T) {
	store := newTestStore(t)
	defaultStore, err := store.Context(DefaultContext)
	if err != nil {
		t.Fatal(err)
	}
	workStore, err := store.Context("work")
	if err != nil {
		t.Fatal(err)
	}
	if err := defaultStore.SaveCredentials(Credentials{OrgID: 1, ClientID: "a", TeamID: "a", KeyID: "a", PrivateKeyPath: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := workStore.SaveCredentials(Credentials{OrgID: 2, ClientID: "b", TeamID: "b", KeyID: "b", PrivateKeyPath: "b"}); err != nil {
		t.Fatal(err)
	}
	got, err := defaultStore.LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if got.OrgID != 1 {
		t.Fatalf("expected default org 1, got %+v", got)
	}
	got, err = workStore.LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if got.OrgID != 2 {
		t.Fatalf("expected work org 2, got %+v", got)
	}
}

func TestContextLifecycle(t *testing.T) {
	store := newTestStore(t)
	names, err := store.ListContexts()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Fatalf("expected one context, got %#v", names)
	}
	workStore, err := store.Context("work")
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureDir(t, workStore.Dir()); err != nil {
		t.Fatal(err)
	}
	if err := store.SetActiveContext("work"); err != nil {
		t.Fatal(err)
	}
	active, err := store.ActiveContext()
	if err != nil {
		t.Fatal(err)
	}
	if active != "work" {
		t.Fatalf("expected active work, got %q", active)
	}
	if err := store.RemoveContext("work"); err != nil {
		t.Fatal(err)
	}
	active, err = store.ActiveContext()
	if err != nil {
		t.Fatal(err)
	}
	if active != DefaultContext {
		t.Fatalf("expected active to reset to default, got %q", active)
	}
}

func TestActiveContextFallsBackWhenStateMissing(t *testing.T) {
	store := newTestStore(t)
	if err := store.SetActiveContext("work"); err != nil {
		t.Fatal(err)
	}
	names, err := store.ListContexts()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Fatalf("expected only default context, got %#v", names)
	}
	active, err := store.ActiveContext()
	if err != nil {
		t.Fatal(err)
	}
	if active != DefaultContext {
		t.Fatalf("expected fallback to default, got %q", active)
	}
}

func TestRemoveDefaultContextErrors(t *testing.T) {
	store := newTestStore(t)
	if err := store.RemoveContext(DefaultContext); err == nil {
		t.Fatal("expected error removing default context")
	}
	if err := store.RemoveContext("missing"); err == nil {
		t.Fatal("expected error removing unknown context")
	}
}

func TestValidContextName(t *testing.T) {
	valid := []string{"default", "work", "work-2", "my_prod", "A1"}
	invalid := []string{"", "bad/name", "bad name", "bad..name", "na me", "../x", "with:colon"}
	for _, name := range valid {
		if !ValidContextName(name) {
			t.Errorf("expected %q to be valid", name)
		}
	}
	for _, name := range invalid {
		if ValidContextName(name) {
			t.Errorf("expected %q to be invalid", name)
		}
	}
}

func TestContextNameValidationError(t *testing.T) {
	store := newTestStore(t)
	if _, err := store.Context("../escape"); err == nil {
		t.Fatal("expected path traversal context name to be rejected")
	} else if !strings.Contains(err.Error(), "invalid context name") {
		t.Fatalf("unexpected error: %v", err)
	}
}
