package lib

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/OZON08/openvpn-ui/models"
)

// maxRangeSize keeps the lists of free addresses short enough to pick from.
const maxRangeSize = 512

var (
	ErrRangeName      = errors.New("the range needs a name")
	ErrRangeNameTaken = errors.New("another range has this name")
	ErrRangeNetworks  = errors.New("the first and the last address are in different networks")
	ErrRangeOrder     = errors.New("the last address is before the first one")
	ErrRangeSize      = fmt.Errorf("a range has at most %d addresses", maxRangeSize)
)

// RangeOverlapError names the other range.
type RangeOverlapError struct{ Name string }

func (e RangeOverlapError) Error() string { return fmt.Sprintf("the range overlaps %q", e.Name) }

// RangeState is a range with its addresses. Without a network of the server it is not valid and offers none.
type RangeState struct {
	models.IPRange
	Network       Network
	Valid, InPool bool // InPool: the server also gives out some of its addresses dynamically
	Size, Taken   int
	Free          []string
}

// span holds the addresses from first to last.
type span struct{ first, last netip.Addr }

func (s span) overlaps(other span) bool {
	return !s.last.Less(other.first) && !other.last.Less(s.first)
}

func (s span) size() int { return number(s.last) - number(s.first) + 1 }

func number(ip netip.Addr) int {
	b := ip.As4()
	return int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
}

func parseSpan(first, last string) (s span, field string, err error) {
	if s.first, err = netip.ParseAddr(first); err != nil || !s.first.Is4() {
		return s, "first", ErrAddressInvalid
	}
	if s.last, err = netip.ParseAddr(last); err != nil || !s.last.Is4() {
		return s, "last", ErrAddressInvalid
	}
	return s, "", nil
}

// place returns the network and the addresses of a range, or the field that is wrong.
func place(networks []Network, r models.IPRange) (n Network, s span, field string, err error) {
	if s, field, err = parseSpan(r.First, r.Last); err != nil {
		return n, s, field, err
	}
	n, ok := networkOf(networks, s.first)
	end, endOK := networkOf(networks, s.last)
	switch {
	case !ok:
		return n, s, "first", ErrAddressOutside
	case n.reserved(s.first):
		return n, s, "first", ErrAddressReserved
	case !endOK:
		return n, s, "last", ErrAddressOutside
	case end != n:
		return n, s, "last", ErrRangeNetworks
	case n.reserved(s.last):
		return n, s, "last", ErrAddressReserved
	case s.last.Less(s.first):
		return n, s, "last", ErrRangeOrder
	case s.size() > maxRangeSize:
		return n, s, "last", ErrRangeSize
	}
	return n, s, "", nil
}

// CheckRange reports what is wrong with a new or changed range, and in which field.
func (s StaticClients) CheckRange(r models.IPRange, others []models.IPRange) (field string, err error) {
	if strings.TrimSpace(r.Name) == "" {
		return "name", ErrRangeName
	}
	networks, err := s.Networks()
	if err != nil {
		return "first", err
	}
	_, own, field, err := place(networks, r)
	if err != nil {
		return field, err
	}
	for _, other := range others {
		if other.Id == r.Id {
			continue
		}
		if strings.EqualFold(other.Name, strings.TrimSpace(r.Name)) {
			return "name", ErrRangeNameTaken
		}
		if taken, _, err := parseSpan(other.First, other.Last); err == nil && own.overlaps(taken) {
			return "first", RangeOverlapError{other.Name}
		}
	}
	return "", nil
}

// Ranges returns the state of the ranges in the order of their addresses, the ones without a network last.
func (s StaticClients) Ranges(ranges []models.IPRange, connected map[string]string) []RangeState {
	networks, _ := s.Networks()
	taken := map[string]bool{}
	for _, address := range s.Addresses() {
		taken[address] = true
	}
	for address := range connected {
		taken[address] = true
	}
	pool, hasPool := s.pool()
	states := make([]RangeState, 0, len(ranges))
	for _, r := range ranges {
		state := RangeState{IPRange: r}
		n, own, _, err := place(networks, r)
		if err == nil {
			state.Network, state.Valid, state.Size = n, true, own.size()
			state.InPool = hasPool && own.overlaps(pool)
			for ip := own.first; !own.last.Less(ip); ip = ip.Next() {
				if taken[ip.String()] {
					state.Taken++
				} else {
					state.Free = append(state.Free, ip.String())
				}
			}
		}
		states = append(states, state)
	}
	slices.SortFunc(states, func(a, b RangeState) int {
		if a.Valid != b.Valid {
			if a.Valid {
				return -1
			}
			return 1
		}
		first, _ := netip.ParseAddr(a.First)
		second, _ := netip.ParseAddr(b.First)
		return first.Compare(second)
	})
	return states
}

// pool returns the addresses that the server gives out dynamically.
func (s StaticClients) pool() (pool span, ok bool) {
	for _, unit := range parseConf(s.conf) {
		fields := strings.Fields(unit.key)
		switch {
		case unit.name == "ifconfig-pool" && len(fields) > 2:
			pool, _, err := parseSpan(fields[1], fields[2])
			return pool, err == nil
		case unit.name == "server" && len(fields) == 3:
			if prefix, valid := parseNetwork(fields[1], fields[2]); valid {
				n := Network{Prefix: prefix}
				pool, ok = span{n.Addr().Next().Next(), n.last().Prev()}, true
			}
		}
	}
	return pool, ok
}

// PoolAdvice returns the lines for server.conf that move the dynamic addresses into the largest part of the
// network without ranges. It is empty if nothing overlaps or no room is left.
func (s StaticClients) PoolAdvice(ranges []models.IPRange) []string {
	states := s.Ranges(ranges, nil)
	if !slices.ContainsFunc(states, func(r RangeState) bool { return r.InPool }) {
		return nil
	}
	networks, _ := s.Networks()
	index := slices.IndexFunc(networks, func(n Network) bool { return n.Server })
	if index < 0 {
		return nil
	}
	n := networks[index]
	var largest span
	next := n.Addr().Next().Next()
	add := func(before netip.Addr) {
		if gap := (span{next, before.Prev()}); next.Less(before) && (!largest.first.IsValid() || gap.size() > largest.size()) {
			largest = gap
		}
	}
	for _, r := range states {
		if r.Valid && r.Network == n {
			own, _, _ := parseSpan(r.First, r.Last)
			add(own.first)
			next = own.last.Next()
		}
	}
	add(n.last())
	if !largest.first.IsValid() {
		return nil
	}
	mask := net.IP(net.CIDRMask(n.Bits(), 32))
	return []string{
		fmt.Sprintf("server %s %s nopool", n.Addr(), mask),
		fmt.Sprintf("ifconfig-pool %s %s %s", largest.first, largest.last, mask),
	}
}
