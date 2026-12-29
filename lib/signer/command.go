package signer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const usage = `usage:
  openvpn-signer              answer requests of OpenVPN UI
  openvpn-signer import PKI   take over the authority of the directory PKI, which stays unchanged
  openvpn-signer sign-server  sign the request on standard input for a server
  openvpn-signer status       show how the running signer is doing
`

// Main runs the command and returns the exit code.
func Main(args []string, env func(string) string, in io.Reader, out, errs io.Writer) int {
	dir := cmp.Or(env("SIGNER_DIR"), "/ca")
	socket := cmp.Or(env("SIGNER_SOCKET"), "/run/signer/signer.sock")
	admin := filepath.Join(dir, "admin.sock")
	var err error
	switch command := cmp.Or(append(args, "")[0], "serve"); {
	case command == "serve" && len(args) == 0:
		err = run(dir, socket, admin, env)
	case command == "import" && len(args) == 2:
		var report Report
		if report, err = Import(args[1], dir); err == nil {
			_, _ = fmt.Fprintf(out, "Taken over: %d valid and %d revoked certificates.\n"+
				"Next: check that OpenVPN UI works with the signer. Then move private/ca.key out of the PKI to a safe place outside of this server.\n",
				report.Certificates, report.Revoked)
		}
		var denied *fs.PathError
		if errors.Is(err, fs.ErrPermission) && errors.As(err, &denied) && strings.HasPrefix(denied.Path, args[1]) {
			err = fmt.Errorf("%w. Restart the container of OpenVPN UI, which lets the signer read these files, wait until it answers, and try again", err)
		}
	case command == "sign-server" && len(args) == 1:
		var csr, cert []byte
		if csr, err = io.ReadAll(io.LimitReader(in, maxBody)); err == nil {
			if cert, err = (Client{Socket: admin}).SignServer(csr); err == nil {
				_, err = out.Write(cert)
			}
		}
	case command == "status" && len(args) == 1:
		var status Status
		if status, err = (Client{Socket: socket}).Status(); err == nil {
			err = json.NewEncoder(out).Encode(status)
		}
	default:
		_, _ = io.WriteString(errs, usage)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(errs, "openvpn-signer:", err)
		return 1
	}
	return 0
}

func run(dir, socket, admin string, env func(string) string) error {
	var limits Limits
	for _, setting := range []struct {
		name            string
		value           *int
		standard, limit int
	}{{"SIGNER_MAX_DAYS", &limits.MaxDays, 825, 3650}, {"SIGNER_MAX_PER_DAY", &limits.MaxPerDay, 50, 10000}} {
		number, err := strconv.Atoi(cmp.Or(env(setting.name), strconv.Itoa(setting.standard)))
		if err != nil || number < 1 || number > setting.limit {
			return fmt.Errorf("%s must be a number from 1 to %d", setting.name, setting.limit)
		}
		*setting.value = number
	}
	unlock, err := lock(dir)
	if err != nil {
		return err
	}
	defer unlock()
	a, err := Open(dir, limits)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w. Take over an authority first, with: openvpn-signer import PKI", err)
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("The signer answers on %s, at most %d certificates a day, valid for at most %d days", socket, limits.MaxPerDay, limits.MaxDays)
	return Serve(ctx, a, socket, admin)
}

// lock makes sure that only one process writes the ledger.
func lock(dir string) (unlock func(), err error) {
	file, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("a signer runs already with %s", dir)
	}
	return func() { _ = file.Close() }, nil
}
