package controllers

import (
	"fmt"
	"testing"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/lib/signer"
)

func TestSignerErrors(t *testing.T) {
	c := &BaseController{}
	for want, err := range map[string]error{
		"The signer does not answer. Check the container openvpn-signer.":                                       fmt.Errorf("%w: dial", signer.ErrUnavailable),
		"The signer has issued as many certificates today as SIGNER_MAX_PER_DAY allows.":                        fmt.Errorf("%w: 50", signer.ErrLimit),
		"The signer refused the request: this name belongs to the server":                                       fmt.Errorf("%w: this name belongs to the server", signer.ErrRefused),
		"This is not possible here, because the signer keeps the certificate authority.":                        lib.ErrKeepsAuthority,
		"OpenVPN UI cannot use the signer. The start page shows the reason.":                                    lib.ErrSignerSetting,
		"The clocks of this server and of the signer differ too much. Set both by a time server and try again.": fmt.Errorf("%w: from", lib.ErrClock),
		"else": fmt.Errorf("else"),
	} {
		if got := c.signerError(err, "else"); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	const reason = "OpenVPN UI cannot use the signer. The start page shows the reason."
	for _, err := range []error{&signer.WrongPinError{}, signer.ErrNotAccepted} { // both are ErrUnavailable, too
		if got := c.signerError(fmt.Errorf("%w: %w", signer.ErrUnavailable, err), "else"); got != reason {
			t.Errorf("%v: %q", err, got)
		}
	}
}
