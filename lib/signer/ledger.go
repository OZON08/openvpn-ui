package signer

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Action is what an entry of the ledger tells.
type Action string

const (
	ActionSign   Action = "sign"
	ActionRevoke Action = "revoke"
	ActionRefuse Action = "refuse"
	ActionImport Action = "import" // a valid certificate from before the signer
	ActionServer Action = "server" // the name of the server, which no client gets
)

// Entry is a line of the ledger.
type Entry struct {
	Time    time.Time  `json:"time"`
	Action  Action     `json:"action"`
	Serial  string     `json:"serial,omitempty"`
	Name    string     `json:"name,omitempty"`
	Expires *time.Time `json:"expires,omitempty"`
	Reason  string     `json:"reason,omitempty"`
}

func ledgerPath(dir string) string { return filepath.Join(dir, "ledger.jsonl") }

// appendLedger returns after the entry is on the disk.
func appendLedger(dir string, entry Entry) error {
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(ledgerPath(dir), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err == nil {
		if _, err = file.Write(append(line, '\n')); err == nil {
			err = file.Sync()
		}
		if err != nil { // the next entry must not continue half a line
			err = errors.Join(err, file.Truncate(info.Size()))
		}
	}
	return errors.Join(err, file.Close())
}

// readLedger stops at everything it does not understand, because a lost line could be a revocation.
func readLedger(dir string) ([]Entry, error) {
	file, err := os.Open(ledgerPath(dir))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var entries []Entry
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		var entry Entry
		if err := json.Unmarshal(lines.Bytes(), &entry); err != nil {
			return nil, fmt.Errorf("line %d of the ledger is damaged: %w", len(entries)+1, err)
		}
		switch entry.Action {
		case ActionSign, ActionRevoke, ActionRefuse, ActionImport, ActionServer:
			entries = append(entries, entry)
		default:
			return nil, fmt.Errorf("line %d of the ledger has the unknown action %q", len(entries)+1, entry.Action)
		}
	}
	return entries, lines.Err()
}
