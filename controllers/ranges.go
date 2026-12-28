package controllers

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
)

// accessWait is longer than the server needs to notice new rights.
const accessWait = 5 * time.Second

var errAccessUnavailable = errors.New("the server cannot apply access rights")

// RangesController divides the networks of the server into named ranges.
type RangesController struct {
	BaseController
}

// networkView is a network with its ranges and the access its clients have.
type networkView struct {
	lib.Network
	Access string
	Ranges []rangeView
}

// rangeView is a range with the rights of its clients. State is empty for full access.
type rangeView struct {
	lib.RangeState
	Rights, State, Note string
	Active              bool
}

// accessChoice is a radio button of the form.
type accessChoice struct {
	Value, Label, Help string
	Checked, Disabled  bool
}

func (c *RangesController) NestPrepare() {
	c.RequireAdmin()
	c.Data["breadcrumbs"] = &BreadCrumbs{Title: "IP ranges"}
}

func (c *RangesController) Get() {
	form := models.IPRange{}
	if id, _ := c.GetInt64("edit"); id != 0 {
		form = c.find(id, c.load())
	}
	c.show(form, "", "")
}

// Post saves a new or a changed range.
func (c *RangesController) Post() {
	ranges := c.load()
	id, _ := c.GetInt64("id")
	form := models.IPRange{}
	if id != 0 {
		form = c.find(id, ranges)
	}
	for name, field := range map[string]*string{"name": &form.Name, "first": &form.First, "last": &form.Last, "description": &form.Description} {
		*field = strings.TrimSpace(c.GetString(name))
	}
	former := form.Access
	c.readAccess(&form)
	field, err := lib.OpenStaticClients().CheckRange(form, ranges)
	if access := lib.OpenAccessFiles().Read(); err == nil && form.Access != former && form.Access != "" && !canRestrict(access) {
		field, err = "access", errAccessUnavailable
	}
	if err == nil {
		field, err = "name", form.Save()
	}
	if err != nil {
		c.show(form, field, c.rangeError(err))
		return
	}
	c.audit("range.save", form.Name, strings.TrimSpace(form.First+"-"+form.Last+" "+form.Access))
	c.done(c.T(`The range "%s" is saved.`), form.Name)
}

// Delete removes a range. The clients keep their addresses.
func (c *RangesController) Delete() {
	id, _ := c.GetInt64(":id")
	form := c.find(id, c.load())
	if err := form.Delete(); err != nil {
		logs.Error(err)
		c.Abort("500")
	}
	c.audit("range.delete", form.Name)
	c.done(c.T(`The range "%s" is removed. Its clients keep their addresses.`), form.Name)
}

// readAccess keeps the rights if the form has no such field.
func (c *RangesController) readAccess(form *models.IPRange) {
	switch access := c.GetString("access"); access {
	case "":
	case "full":
		form.Access = ""
	case models.AccessHome, models.AccessInternet:
		form.Access = access
	default:
		c.CustomAbort(http.StatusBadRequest, "Unknown access rights")
	}
}

func canRestrict(access lib.ServerAccess) bool { return access.Supported && !access.ByHand }

// done hands the rights over to the server and waits, so that the page normally shows them as active.
func (c *RangesController) done(message, name string) {
	flash := web.NewFlash()
	switch err := lib.SyncAccess(); {
	case err == nil:
		lib.OpenAccessFiles().Wait(c.load(), accessWait)
		flash.Success(message, name)
	case errors.Is(err, lib.ErrAccessByHand):
		flash.Success(message, name)
	default:
		logs.Error(err)
		flash.Warning(message+" "+c.T("The access rights could not be handed over to the server, see the log of OpenVPN UI."), name)
	}
	c.redirectWithFlash(flash, c.URLFor("RangesController.Get"))
}

func (c *RangesController) load() []models.IPRange {
	ranges, err := models.IPRanges()
	if err != nil {
		logs.Error(err)
	}
	return ranges
}

// find ends the request if the range does not exist.
func (c *RangesController) find(id int64, ranges []models.IPRange) models.IPRange {
	index := slices.IndexFunc(ranges, func(r models.IPRange) bool { return r.Id == id })
	if index < 0 {
		c.CustomAbort(http.StatusNotFound, "Not found")
	}
	return ranges[index]
}

func (c *RangesController) show(form models.IPRange, errorField, errorText string) {
	clients, ranges, access := lib.OpenStaticClients(), c.load(), lib.OpenAccessFiles().Read()
	active := access.Active(ranges)
	networks, err := clients.Networks()
	if err != nil {
		c.Data["networksError"] = c.addressError(err)
	}
	var views []networkView
	for _, n := range networks {
		views = append(views, networkView{Network: n, Access: c.accessOf(n, access)})
	}
	var outside, inPool []lib.RangeState
	for _, r := range clients.Ranges(ranges, connectedAddresses()) {
		if !r.Valid {
			outside = append(outside, r)
			continue
		}
		if r.InPool {
			inPool = append(inPool, r)
		}
		i := slices.IndexFunc(views, func(v networkView) bool { return v.Network == r.Network })
		views[i].Ranges = append(views[i].Ranges, c.rangeView(r, active, access))
	}
	c.Data["networks"], c.Data["outside"], c.Data["inPool"] = views, outside, inPool
	c.Data["access"], c.Data["accessChoices"] = access, c.accessChoices(form.Access, canRestrict(access))
	c.Data["hints"] = clients.AccessHints(ranges, access)
	c.Data["restrictedInPool"] = slices.ContainsFunc(inPool, func(r lib.RangeState) bool { return r.Access != "" })
	c.Data["poolAdvice"] = clients.PoolAdvice(ranges)
	c.Data["form"], c.Data["errorField"], c.Data["errorText"] = form, errorField, errorText
	c.TplName = "ranges.html"
}

func (c *RangesController) accessChoices(chosen string, possible bool) []accessChoice {
	choices := []accessChoice{
		{Value: "full", Help: "The range adds no restriction. The network can still restrict."},
		{Value: models.AccessHome, Help: "No internet while connected, and no other VPN clients."},
		{Value: models.AccessInternet, Help: "No home network and no other VPN clients. On the VPN server only DNS."},
	}
	for i := range choices {
		choice := &choices[i]
		choice.Label, choice.Help = c.T(accessLabel(choice.Value)), c.T(choice.Help)
		choice.Checked = choice.Value == cmp.Or(chosen, "full")
		choice.Disabled = !possible && i > 0 && !choice.Checked
	}
	return choices
}

func accessLabel(access string) string {
	switch access {
	case models.AccessHome:
		return "Only home network"
	case models.AccessInternet:
		return "Only internet"
	}
	return "Home network and internet"
}

func (c *RangesController) rangeView(r lib.RangeState, active bool, access lib.ServerAccess) rangeView {
	view := rangeView{RangeState: r, Rights: c.T(accessLabel(r.Access)), Active: active}
	switch guests, _ := subnetsOf(access); {
	case !holds(guests, r.Network):
	case r.Access == "":
		view.Note = c.T("The network blocks the home network.")
	case r.Access == models.AccessHome:
		view.Note = c.T("The network blocks the home network, so these clients only reach the VPN server.")
	}
	switch {
	case r.Access == "":
	case active:
		view.State = c.T("active")
	case canRestrict(access):
		view.State = c.T("not active yet")
	default:
		view.State = c.T("not active")
	}
	return view
}

// subnetsOf returns the subnets of the firewall. Before 0.7.0 only the own settings can name them.
func subnetsOf(access lib.ServerAccess) (guest, trust []netip.Prefix) {
	if access.Supported {
		return access.Guest, access.Trust
	}
	return lib.ParseSubnets(web.AppConfig.DefaultString("GuestSub", "")), lib.ParseSubnets(web.AppConfig.DefaultString("TrustSub", ""))
}

func holds(subnets []netip.Prefix, n lib.Network) bool {
	return slices.ContainsFunc(subnets, func(s netip.Prefix) bool { return s.Bits() <= n.Bits() && s.Contains(n.Addr()) })
}

// accessOf only names rights that the firewall confirms. Its rules for guests come first.
func (c *RangesController) accessOf(n lib.Network, access lib.ServerAccess) string {
	switch guest, trust := subnetsOf(access); {
	case holds(guest, n):
		return c.T("Guests: internet, no access to the home network")
	case holds(trust, n):
		return c.T("Full access: home network, internet and other clients")
	}
	return ""
}

func (c *RangesController) rangeError(err error) string {
	var overlap lib.RangeOverlapError
	switch {
	case errors.As(err, &overlap):
		return fmt.Sprintf(c.T(`This range overlaps "%s".`), overlap.Name)
	case errors.Is(err, errAccessUnavailable):
		return c.T("The server cannot apply these access rights at the moment.")
	case errors.Is(err, lib.ErrRangeName):
		return c.T("Enter a name.")
	case errors.Is(err, lib.ErrRangeNameTaken):
		return c.T("Another range has this name.")
	case errors.Is(err, lib.ErrRangeNetworks):
		return c.T("Both addresses must be in the same network.")
	case errors.Is(err, lib.ErrRangeOrder):
		return c.T("The last address is before the first one.")
	case errors.Is(err, lib.ErrRangeSize):
		return c.T("A range has at most 512 addresses.")
	}
	return c.addressError(err)
}
