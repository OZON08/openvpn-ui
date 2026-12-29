package controllers

import (
	"errors"
	"strings"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/lib/signer"
)

// signerError explains what the signer answered. Other errors get the text otherwise.
func (c *BaseController) signerError(err error, otherwise string) string {
	var foreign *signer.WrongPinError
	switch {
	case errors.Is(err, lib.ErrSignerSetting), errors.Is(err, signer.ErrNotAccepted), errors.As(err, &foreign):
		return c.T("OpenVPN UI cannot use the signer. The start page shows the reason.")
	case errors.Is(err, lib.ErrClock):
		return c.T("The clocks of this server and of the signer differ too much. Set both by a time server and try again.")
	case errors.Is(err, signer.ErrUnavailable):
		return c.T("The signer does not answer. Check the container openvpn-signer.")
	case errors.Is(err, signer.ErrLimit):
		return c.T("The signer has issued as many certificates today as SIGNER_MAX_PER_DAY allows.")
	case errors.Is(err, signer.ErrRefused):
		_, reason, _ := strings.Cut(err.Error(), ": ")
		return c.T("The signer refused the request:") + " " + c.T(reason)
	case errors.Is(err, lib.ErrKeepsAuthority):
		return c.T("This is not possible here, because the signer keeps the certificate authority.")
	}
	return otherwise
}
