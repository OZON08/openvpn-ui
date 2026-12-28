package lib

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/OZON08/openvpn-ui/models"
)

func ipRange(id int64, name, first, last string) models.IPRange {
	return models.IPRange{Id: id, Name: name, First: first, Last: last}
}

func TestCheckRange(t *testing.T) {
	s := staticClients(t, clientsConf+"route 10.8.0.0 255.255.0.0\n", nil)
	others := []models.IPRange{ipRange(1, "Family", "10.0.70.10", "10.0.70.49")}
	for _, c := range []struct {
		r     models.IPRange
		field string
		want  error
	}{
		{ipRange(0, "Devices", "10.0.70.50", "10.0.70.99"), "", nil},
		{ipRange(0, "One", "10.0.70.50", "10.0.70.50"), "", nil},
		{ipRange(0, "Largest", "10.8.1.0", "10.8.2.255"), "", nil},
		{ipRange(1, "Family", "10.0.70.10", "10.0.70.60"), "", nil}, // edited, no overlap with itself
		{ipRange(0, " ", "10.0.70.50", "10.0.70.99"), "name", ErrRangeName},
		{ipRange(0, "family", "10.0.70.50", "10.0.70.99"), "name", ErrRangeNameTaken},
		{ipRange(0, "x", "nonsense", "10.0.70.99"), "first", ErrAddressInvalid},
		{ipRange(0, "x", "10.0.70.50", ""), "last", ErrAddressInvalid},
		{ipRange(0, "x", "10.0.99.1", "10.0.99.9"), "first", ErrAddressOutside},
		{ipRange(0, "x", "10.0.70.1", "10.0.70.9"), "first", ErrAddressReserved},
		{ipRange(0, "x", "10.0.70.200", "10.0.70.255"), "last", ErrAddressReserved},
		{ipRange(0, "x", "10.0.70.200", "10.0.71.9"), "last", ErrRangeNetworks},
		{ipRange(0, "x", "10.0.70.99", "10.0.70.50"), "last", ErrRangeOrder},
		{ipRange(0, "x", "10.8.1.0", "10.8.3.0"), "last", ErrRangeSize}, // 513 addresses
		{ipRange(0, "x", "10.0.70.49", "10.0.70.60"), "first", RangeOverlapError{"Family"}},
	} {
		if field, err := s.CheckRange(c.r, others); field != c.field || !errors.Is(err, c.want) {
			t.Errorf("%+v: got %q %v, want %q %v", c.r, field, err, c.field, c.want)
		}
	}
}

func TestRanges(t *testing.T) {
	s := staticClients(t, clientsConf, map[string]string{"alice": "ifconfig-push 10.0.70.11 255.255.255.0\n"})
	got := s.Ranges([]models.IPRange{
		ipRange(3, "Old", "10.9.0.5", "10.9.0.9"),
		ipRange(2, "Guests", "10.0.71.5", "10.0.71.6"),
		ipRange(1, "Family", "10.0.70.9", "10.0.70.12"),
	}, map[string]string{"10.0.70.12": "bob", "10.0.70.99": "carol"})
	if len(got) != 3 || got[0].Name != "Family" || got[1].Name != "Guests" || got[2].Name != "Old" {
		t.Fatalf("not in the order of the addresses: %+v", got)
	}
	if want := []string{"10.0.70.9", "10.0.70.10"}; !slices.Equal(got[0].Free, want) || got[0].Taken != 2 || got[0].Size != 4 ||
		!got[0].Valid || !got[0].InPool || got[0].Network.String() != "10.0.70.0/24" {
		t.Errorf("Family: %+v", got[0])
	}
	if !got[1].Valid || got[1].InPool {
		t.Errorf("Guests: %+v", got[1])
	}
	if got[2].Valid || len(got[2].Free) != 0 {
		t.Errorf("outside of all networks: %+v", got[2])
	}
}

func TestPool(t *testing.T) {
	for conf, want := range map[string]string{
		"server 10.0.70.0 255.255.255.0\n": "10.0.70.2-10.0.70.254",
		"server 10.0.70.0 255.255.255.0 nopool\nifconfig-pool 10.0.70.100 10.0.70.200 255.255.255.0\n": "10.0.70.100-10.0.70.200",
		"server 10.0.70.0 255.255.255.0 nopool\n":                                                      "",
		"ifconfig-pool nonsense 10.0.70.200\n":                                                         "",
		"":                                                                                             "",
	} {
		got := ""
		if pool, ok := staticClients(t, conf, nil).pool(); ok {
			got = pool.first.String() + "-" + pool.last.String()
		}
		if got != want {
			t.Errorf("%q: got %s, want %s", conf, got, want)
		}
	}
}

func TestPoolAdvice(t *testing.T) {
	s := staticClients(t, clientsConf, nil)
	ranges := []models.IPRange{ipRange(1, "Family", "10.0.70.10", "10.0.70.49"), ipRange(2, "Devices", "10.0.70.50", "10.0.70.99")}
	want := []string{"server 10.0.70.0 255.255.255.0 nopool", "ifconfig-pool 10.0.70.100 10.0.70.254 255.255.255.0"}
	if got := s.PoolAdvice(ranges); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	if got := s.PoolAdvice([]models.IPRange{ipRange(3, "Guests", "10.0.71.5", "10.0.71.6")}); got != nil {
		t.Errorf("no overlap: %q", got)
	}
	if got := s.PoolAdvice([]models.IPRange{ipRange(4, "All", "10.0.70.2", "10.0.70.254")}); got != nil {
		t.Errorf("no room for a pool: %q", got)
	}
}
