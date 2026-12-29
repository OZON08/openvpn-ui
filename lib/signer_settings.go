package lib

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OZON08/openvpn-ui/lib/signer"
	"github.com/beego/beego/v2/server/web"
)

// ErrSignerSetting stops every action until the settings are right. easyrsa never takes over then.
var ErrSignerSetting = errors.New("the settings of the signer are wrong")

// Reasons for ErrSignerSetting, which the pages translate.
const (
	settingBoth    = "SIGNER_SOCKET is for a signer on this host, SIGNER_ADDRESS and SIGNER_PIN for one on another machine. Use one of both ways."
	settingAddress = "SIGNER_ADDRESS needs a host and a port, for example 10.0.50.10:8443."
	settingPin     = "SIGNER_PIN needs the fingerprint that the gate of the signer shows. It begins with sha256:."
	settingKey     = "The key of OpenVPN UI for the signer cannot be read or created. See the log."
)

type settingError struct{ reason string }

func (e settingError) Error() string { return ErrSignerSetting.Error() + ": " + e.reason }
func (e settingError) Unwrap() error { return ErrSignerSetting }

func signerSetting(name string) string {
	return strings.TrimSpace(web.AppConfig.DefaultString(name, ""))
}

// UsesSigner reports whether the key is kept outside of the PKI, even if the settings are not complete.
func UsesSigner() bool {
	return signerSetting("SignerSocket")+signerSetting("SignerAddress")+signerSetting("SignerPin") != ""
}

func signerIdentity() (signer.Identity, error) {
	return signer.LoadIdentity(filepath.Join(filepath.Dir(web.AppConfig.DefaultString("dbPath", "")), "signer.key"))
}

// signerClient is the only place that reads the settings.
func signerClient() (signer.Client, error) {
	socket, address, pin := signerSetting("SignerSocket"), signerSetting("SignerAddress"), signerSetting("SignerPin")
	if socket != "" {
		if address+pin != "" {
			return signer.Client{}, settingError{settingBoth}
		}
		return signer.Client{Socket: socket}, nil
	}
	if host, port, err := net.SplitHostPort(address); err != nil || host == "" || port == "" {
		return signer.Client{}, settingError{settingAddress}
	}
	pins, err := signer.ParsePins(pin)
	if err != nil {
		return signer.Client{}, settingError{settingPin}
	}
	own, err := signerIdentity()
	if err != nil {
		return signer.Client{}, fmt.Errorf("%w (%w)", settingError{settingKey}, err)
	}
	return signer.Client{Address: address, Own: own, Pins: pins}, nil
}

// CurrentAuthority follows the settings.
func CurrentAuthority() Authority {
	if !UsesSigner() {
		return EasyRSAAuthority{}
	}
	client, err := signerClient()
	if err != nil {
		return noAuthority{err}
	}
	return SignerAuthority{Client: client}
}

// noAuthority refuses everything.
type noAuthority struct{ err error }

func (a noAuthority) Issue(string, string, func(string) error) error { return a.err }
func (a noAuthority) Renew(string, string, string, string) error     { return a.err }
func (a noAuthority) Revoke(string, string, string) error            { return a.err }
func (a noAuthority) RenewCRL() error                                { return a.err }

// SignerState is what administrators see on the start page.
type SignerState struct {
	Remote      bool   // on another machine
	Setting     string // what is wrong with the settings
	Down        bool
	NotAccepted bool   // the gate does not know the key of this UI
	SeenPin     string // of a gate that is not the expected one
	OwnPin      string
	ClockOff    int  // minutes
	KeyLeft     bool // the UI can still read a copy of the key
}

// ReadSigner returns nil without a signer.
func ReadSigner() *SignerState {
	if !UsesSigner() {
		return nil
	}
	_, keyErr := os.Stat(pkiPath("private", "ca.key"))
	keyLeft := !errors.Is(keyErr, fs.ErrNotExist)
	state := &SignerState{Remote: signerSetting("SignerSocket") == ""}
	state.KeyLeft = keyLeft && !state.Remote // the other machine may still need to import it
	if state.Remote {
		if own, err := signerIdentity(); err == nil {
			state.OwnPin = own.Pin.String()
		}
	}
	client, err := signerClient()
	var setting settingError
	if errors.As(err, &setting) {
		state.Setting = setting.reason
		return state
	}
	status, err := client.Status()
	var wrong *signer.WrongPinError
	switch {
	case errors.As(err, &wrong):
		state.SeenPin = wrong.Seen.String()
	case errors.Is(err, signer.ErrNotAccepted):
		state.NotAccepted = true
	case err != nil:
		state.Down = true
	default:
		state.KeyLeft = keyLeft
		state.ClockOff = clockOff(status.Time, time.Now())
	}
	return state
}

// clockOff returns whole minutes. Signers of 0.13 do not tell their time.
func clockOff(signer, own time.Time) int {
	if signer.IsZero() {
		return 0
	}
	return int(signer.Sub(own).Abs() / time.Minute)
}
