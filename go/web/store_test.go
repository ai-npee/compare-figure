package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreExclusiveOwnershipAndIndexFailureUnlock(t *testing.T) {
	dir := t.TempDir()
	first, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := OpenStore(dir); err == nil {
		second.Close()
		t.Fatal("concurrent helper owns same state")
	}
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := OpenStore(dir)
	if err != nil {
		t.Fatal("clean shutdown did not release ownership", err)
	}
	run, err := second.CreateRun("corrupt-index")
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
	filename := filepath.Join(dir, "runs", run.ID, "job.json")
	if err = os.WriteFile(filename, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if store, err := OpenStore(dir); err == nil {
		store.Close()
		t.Fatal("corrupt index accepted")
	}
	if _, err = os.Stat(filepath.Join(dir, ".helper.lock")); !os.IsNotExist(err) {
		t.Fatal("startup failure left owned lock", err)
	}
}
