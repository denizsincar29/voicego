//go:build windows

package winplatform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExclusiveLock(t *testing.T) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		t.Fatal("LOCALAPPDATA unavailable")
	}
	dir, err := os.MkdirTemp(base, "voicego-lock-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := EnsurePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "lock")
	a, err := OpenRegular(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := OpenRegular(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if ok, err := TryLock(a); err != nil || !ok {
		t.Fatalf("first lock: %v %v", ok, err)
	}
	if ok, err := TryLock(b); err != nil || ok {
		t.Fatalf("second lock: %v %v", ok, err)
	}
	Unlock(a)
	if ok, err := TryLock(b); err != nil || !ok {
		t.Fatalf("after unlock: %v %v", ok, err)
	}
	Unlock(b)
}
