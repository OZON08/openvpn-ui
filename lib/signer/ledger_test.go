package signer

import (
	"os"
	"syscall"
	"testing"
	"time"
)

// A full disk must not leave half a line, because the next entry would continue it.
func TestAFailedEntryLeavesNoTrace(t *testing.T) {
	dir := t.TempDir()
	entry := Entry{Time: time.Now(), Action: ActionRevoke, Serial: "0A"}
	if err := appendLedger(dir, entry); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(ledgerPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	var former syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &former); err != nil {
		t.Fatal(err)
	}
	full := former
	full.Cur = uint64(info.Size()) + 10
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &full); err != nil {
		t.Fatal(err)
	}
	failure := appendLedger(dir, entry)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &former); err != nil {
		t.Fatal(err)
	}
	if failure == nil {
		t.Fatal("the entry was written")
	}
	entry.Serial = "0B"
	if err := appendLedger(dir, entry); err != nil {
		t.Fatal(err)
	}
	entries, err := readLedger(dir)
	if err != nil || len(entries) != 2 || entries[1].Serial != "0B" {
		t.Errorf("ledger: %v, %v", entries, err)
	}
}
