package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
)

// RangesController divides the networks of the server into named ranges.
type RangesController struct {
	BaseController
}

// networkView is a network with its ranges and the access its clients have.
type networkView struct {
	lib.Network
	Access string
	Ranges []lib.RangeState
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
	field, err := lib.OpenStaticClients().CheckRange(form, ranges)
	if err == nil {
		field, err = "name", form.Save()
	}
	if err != nil {
		c.show(form, field, c.rangeError(err))
		return
	}
	c.audit("range.save", form.Name, form.First+"-"+form.Last)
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

func (c *RangesController) done(message, name string) {
	flash := web.NewFlash()
	flash.Success(message, name)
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
	clients, ranges := lib.OpenStaticClients(), c.load()
	networks, err := clients.Networks()
	if err != nil {
		c.Data["networksError"] = c.addressError(err)
	}
	var views []networkView
	for _, n := range networks {
		views = append(views, networkView{Network: n, Access: c.accessOf(n)})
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
		views[i].Ranges = append(views[i].Ranges, r)
	}
	c.Data["networks"], c.Data["outside"], c.Data["inPool"] = views, outside, inPool
	c.Data["poolAdvice"] = clients.PoolAdvice(ranges)
	c.Data["form"], c.Data["errorField"], c.Data["errorText"] = form, errorField, errorText
	c.TplName = "ranges.html"
}

// accessOf only names rights that the settings of the firewall confirm. Its rules for guests come first.
func (c *RangesController) accessOf(n lib.Network) string {
	for _, access := range []struct{ setting, text string }{
		{"GuestSub", "Guests: internet, no access to the home network"},
		{"TrustSub", "Full access: home network, internet and other clients"},
	} {
		subnet, err := netip.ParsePrefix(web.AppConfig.DefaultString(access.setting, ""))
		if err == nil && subnet.Bits() <= n.Bits() && subnet.Contains(n.Addr()) {
			return c.T(access.text)
		}
	}
	return ""
}

func (c *RangesController) rangeError(err error) string {
	var overlap lib.RangeOverlapError
	switch {
	case errors.As(err, &overlap):
		return fmt.Sprintf(c.T(`This range overlaps "%s".`), overlap.Name)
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
