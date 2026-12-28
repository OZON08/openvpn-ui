package models

import "github.com/beego/beego/v2/client/orm"

// Access rights of a range. Everything else is full access, also ranges from before 0.12.
const (
	AccessHome     = "home"     // only the home network
	AccessInternet = "internet" // only the internet
)

// IPRange is a named part of a network of the server, from its first to its last address.
type IPRange struct {
	Id          int64  `orm:"auto"`
	Name        string `orm:"size(64);unique"`
	First       string `orm:"size(15)"`
	Last        string `orm:"size(15)"`
	Description string `orm:"size(255)"`
	Access      string `orm:"size(16);default()"`
}

// TableName keeps the ORM from splitting the abbreviation.
func (r *IPRange) TableName() string { return "ip_range" }

func IPRanges() ([]IPRange, error) {
	var ranges []IPRange
	_, err := orm.NewOrm().QueryTable(new(IPRange)).Limit(-1).All(&ranges)
	return ranges, err
}

// Save inserts a new range or updates the one with this ID.
func (r *IPRange) Save() error {
	o := orm.NewOrm()
	if r.Id == 0 {
		_, err := o.Insert(r)
		return err
	}
	_, err := o.Update(r)
	return err
}

func (r *IPRange) Delete() error {
	_, err := orm.NewOrm().Delete(r)
	return err
}
