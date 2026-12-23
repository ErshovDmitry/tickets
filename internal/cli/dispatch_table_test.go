package cli

import "testing"

func TestStoreHandlerTableCoversStoreCommands(t *testing.T) {
	for cmd := range storeHandlers {
		if !isStoreCommand(cmd) {
			t.Errorf("storeHandlers key %q is not a store command", cmd)
		}
		if storeHandlerFor(cmd) == nil {
			t.Errorf("storeHandlerFor(%q) is nil", cmd)
		}
	}
	if !isStoreCommand("normalize") || !isStoreCommand("archive") {
		t.Fatal("expected normalize and archive to be store commands")
	}
	if isStoreCommand("help") || isStoreCommand("init") || isStoreCommand("bogus") {
		t.Fatal("non-store command reported as store command")
	}
	if storeHandlerFor("bogus") == nil {
		t.Fatal("fallback handler is nil")
	}
}
