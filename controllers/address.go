package controllers

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	mi "github.com/OZON08/openvpn-server-config/server/mi"
	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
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
	case errors.Is(err, errOtherMissing):
		return c.T("Enter the other address.")
	case errors.Is(err, errOtherNotChosen):
		return c.T("Choose \"Other address\" to use this address.")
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

var (
	errOtherMissing   = errors.New("no other address")
	errOtherNotChosen = errors.New("other address not chosen")
)

// AddressController changes the static address of a client. Its certificate stays as it is.
type AddressController struct {
	BaseController
	name string
}

func (c *AddressController) NestPrepare() {
	c.RequireAdmin()
	c.name = c.GetString(":key")
	certs, err := lib.ReadCerts(filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt"))
	if err != nil {
		logs.Error(err)
	}
	if c.name == "server" || !slices.ContainsFunc(certs, func(cert *lib.Cert) bool {
		return cert.Details.Name == c.name && cert.Revocation == ""
	}) {
		c.CustomAbort(http.StatusNotFound, "Not found")
	}
	c.Data["breadcrumbs"] = &BreadCrumbs{Title: "Change the static IP"}
}

func (c *AddressController) Get() {
	c.show(lib.OpenStaticClients().Addresses()[c.name])
}

func (c *AddressController) Post() {
	address, err := c.chosenAddress()
	if err == nil {
		_, err = lib.OpenStaticClients().Set(c.name, address, connectedAddresses())
	}
	if err != nil {
		c.Data["addressProblem"] = c.addressError(err)
		c.show(strings.TrimSpace(c.GetString("staticip")))
		return
	}
	c.audit("cert.address", c.name, cmp.Or(address, "dynamic"))

	flash := web.NewFlash()
	message := c.T(`The address of "%s" is changed. It applies from the next connection on.`)
	if on, _ := c.GetBool("disconnect"); on {
		if err := disconnectClient(c.name); err != nil {
			logs.Error(err)
			flash.Warning(c.T(`The address of "%s" is changed, but the current connection could not be ended. It applies from the next connection on.`), c.name)
			c.redirectWithFlash(flash, c.URLFor("CertificatesController.Get"))
			return
		}
		message = c.T(`The address of "%s" is changed. A current connection was ended, the client connects again with the new address.`)
	}
	flash.Success(message, c.name)
	c.redirectWithFlash(flash, c.URLFor("CertificatesController.Get"))
}

func (c *AddressController) show(chosen string) {
	clients := lib.OpenStaticClients()
	c.Data["name"] = c.name
	c.Data["currentAddress"] = clients.Addresses()[c.name]
	c.Data["hasDefault"] = clients.HasDefault()
	c.Data["otherAddress"] = c.GetString("otherip")
	c.showAddresses(clients, chosen)
	c.TplName = "address.html"
}

// showAddresses fills the list in common/address.html.
func (c *BaseController) showAddresses(clients lib.StaticClients, chosen string) {
	ranges, err := models.IPRanges()
	if err != nil {
		logs.Error(err)
	}
	c.Data["addressRanges"] = slices.DeleteFunc(clients.Ranges(ranges, connectedAddresses()), func(r lib.RangeState) bool { return !r.Valid })
	c.Data["chosenAddress"] = chosen
}

// chosenAddress reads the fields of common/address.html. An empty address is a dynamic one.
func (c *BaseController) chosenAddress() (string, error) {
	chosen, other := strings.TrimSpace(c.GetString("staticip")), strings.TrimSpace(c.GetString("otherip"))
	switch {
	case chosen == "other" && other == "":
		return "", errOtherMissing
	case chosen == "other":
		return other, nil
	case other != "":
		return "", errOtherNotChosen
	}
	return chosen, nil
}

// disconnectClient ends the sessions of a client. Unlike "kill", "client-kill" tells the client, which connects again at once.
func disconnectClient(name string) error {
	client := mi.NewClient(state.GlobalCfg.MINetwork, state.GlobalCfg.MIAddress)
	status, err := client.GetStatus()
	if err != nil {
		return err
	}
	for _, session := range status.ClientList {
		if session.CommonName != name {
			continue
		}
		reply, err := client.Execute("client-kill " + session.ClientID)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(reply, "SUCCESS") {
			return errors.New(strings.TrimSpace(reply))
		}
	}
	return nil
}
