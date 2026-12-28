package controllers

import (
	"errors"
	"fmt"

	mi "github.com/OZON08/openvpn-server-config/server/mi"
	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/core/logs"
)

// connectedAddresses returns the clients by the address they use now. Without the server, nobody is connected.
func connectedAddresses() map[string]string {
	addresses := map[string]string{}
	status, err := mi.NewClient(state.GlobalCfg.MINetwork, state.GlobalCfg.MIAddress).GetStatus()
	if err != nil {
		logs.Warn("connected clients are unknown: %v", err)
		return addresses
	}
	for _, client := range status.ClientList {
		if client.VirtualAddress != "" {
			addresses[client.VirtualAddress] = client.CommonName
		}
	}
	return addresses
}

// addressError explains in the language of the user why an address cannot be used.
func (c *BaseController) addressError(err error) string {
	var taken lib.AddressTakenError
	switch {
	case errors.As(err, &taken):
		return fmt.Sprintf(c.T("The address is already used by \"%s\"."), taken.Name)
	case errors.Is(err, lib.ErrNetworksUnknown):
		return c.T("Static addresses need a network and \"topology subnet\" in server.conf.")
	case errors.Is(err, lib.ErrAddressInvalid):
		return c.T("This is not an IPv4 address, such as 10.0.70.7.")
	case errors.Is(err, lib.ErrAddressOutside):
		return c.T("The address is in no network of the server.")
	case errors.Is(err, lib.ErrAddressReserved):
		return c.T("This address belongs to the network itself or to its gateway.")
	}
	return err.Error()
}
