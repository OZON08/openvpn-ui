// Package monitor parses openvpn-status.log and feeds long-term traffic
// metrics into both SQLite (local, with retention) and InfluxDB v3 (optional
// time-series backend).
package monitor

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// StatusClient is one row from the "CLIENT LIST" section of openvpn-status.log.
// Byte counters are cumulative per session, not per sample.
type StatusClient struct {
	CommonName    string
	RealIP        string
	RealPort      string
	BytesReceived int64
	BytesSent     int64
	ConnectedAt   time.Time
	// VirtualIP comes from the client line or the ROUTING TABLE section.
	VirtualIP string
}

// ParseStatusLog reads an OpenVPN status file (status-version 1 to 3) and returns
// the set of currently connected clients. Unknown lines are skipped; the
// parser is tolerant of timestamp locale differences.
func ParseStatusLog(path string) ([]StatusClient, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	clients := map[string]*StatusClient{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	section := ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := splitColumns(line)
		switch {
		case line == "OpenVPN CLIENT LIST":
			section = "client-v2"
			continue
		case line == "ROUTING TABLE":
			section = "routing-v2"
			continue
		case line == "GLOBAL STATS":
			section = "stats"
			continue
		case line == "END":
			section = "end"
			continue
		case fields[0] == "TITLE" || fields[0] == "TIME" || fields[0] == "HEADER":
			continue
		case fields[0] == "CLIENT_LIST":
			if c := parseV3ClientLine(fields); c != nil {
				clients[c.connectionKey()] = c
			}
			continue
		case fields[0] == "ROUTING_TABLE":
			vip, cn, addr := parseV3RoutingLine(fields)
			setVirtualIP(clients, vip, cn, addr)
			continue
		}

		switch section {
		case "client-v2":
			// Skip the column header row.
			if strings.HasPrefix(line, "Common Name,") {
				continue
			}
			if c := parseV2ClientLine(line); c != nil {
				clients[c.connectionKey()] = c
			}
		case "routing-v2":
			if strings.HasPrefix(line, "Virtual Address,") {
				continue
			}
			vip, cn, addr := parseV2RoutingLine(line)
			setVirtualIP(clients, vip, cn, addr)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	out := make([]StatusClient, 0, len(clients))
	for _, c := range clients {
		out = append(out, *c)
	}
	return out, nil
}

// splitColumns splits a line at tabs (status-version 3) or commas (1 and 2).
func splitColumns(line string) []string {
	if strings.Contains(line, "\t") {
		return strings.Split(line, "\t")
	}
	return strings.Split(line, ",")
}

// connectionKey identifies one connection. With duplicate-cn a name has several.
func (c *StatusClient) connectionKey() string {
	return c.CommonName + "\x00" + FormatAddr(c.RealIP, c.RealPort)
}

// setVirtualIP keeps the address of the client, preferably IPv4. The table lists it in random order with
// the networks behind the client (192.168.1.0/24) and the devices found there (192.168.1.20C).
func setVirtualIP(clients map[string]*StatusClient, virtualIP, commonName, realAddress string) {
	if strings.Contains(virtualIP, "/") || strings.HasSuffix(virtualIP, "C") {
		return
	}
	host, port := splitHostPort(realAddress)
	key := (&StatusClient{CommonName: commonName, RealIP: host, RealPort: port}).connectionKey()
	if c, ok := clients[key]; ok && (c.VirtualIP == "" || net.ParseIP(c.VirtualIP).To4() == nil && net.ParseIP(virtualIP).To4() != nil) {
		c.VirtualIP = virtualIP
	}
}

// parseV2ClientLine parses:
//   Common Name,Real Address,Bytes Received,Bytes Sent,Connected Since[,Connected Since (time_t)[,Username[,Client ID[,Peer ID[,Data Channel Cipher]]]]]
func parseV2ClientLine(line string) *StatusClient {
	fields := strings.Split(line, ",")
	if len(fields) < 5 {
		return nil
	}
	c := &StatusClient{CommonName: fields[0]}
	c.RealIP, c.RealPort = splitHostPort(fields[1])
	c.BytesReceived, _ = strconv.ParseInt(strings.TrimSpace(fields[2]), 10, 64)
	c.BytesSent, _ = strconv.ParseInt(strings.TrimSpace(fields[3]), 10, 64)
	// Prefer the time_t column when present — it is locale-free.
	if len(fields) >= 6 {
		if ts, err := strconv.ParseInt(strings.TrimSpace(fields[5]), 10, 64); err == nil && ts > 0 {
			c.ConnectedAt = time.Unix(ts, 0).UTC()
		}
	}
	if c.ConnectedAt.IsZero() {
		c.ConnectedAt = parseConnectedSince(fields[4])
	}
	return c
}

// parseV2RoutingLine parses:
//   Virtual Address,Common Name,Real Address,Last Ref[,Last Ref (time_t)]
func parseV2RoutingLine(line string) (virtualIP, commonName, realAddress string) {
	fields := strings.Split(line, ",")
	if len(fields) < 3 {
		return "", "", ""
	}
	return fields[0], fields[1], fields[2]
}

// parseV3ClientLine parses:
//   CLIENT_LIST,Common Name,Real Address,Virtual Address,Virtual IPv6 Address,
//     Bytes Received,Bytes Sent,Connected Since,Connected Since (time_t),
//     Username,Client ID,Peer ID,Data Channel Cipher
func parseV3ClientLine(fields []string) *StatusClient {
	if len(fields) < 9 {
		return nil
	}
	c := &StatusClient{CommonName: fields[1]}
	c.RealIP, c.RealPort = splitHostPort(fields[2])
	c.VirtualIP = fields[3]
	if c.VirtualIP == "" {
		c.VirtualIP = fields[4]
	}
	c.BytesReceived, _ = strconv.ParseInt(strings.TrimSpace(fields[5]), 10, 64)
	c.BytesSent, _ = strconv.ParseInt(strings.TrimSpace(fields[6]), 10, 64)
	if ts, err := strconv.ParseInt(strings.TrimSpace(fields[8]), 10, 64); err == nil && ts > 0 {
		c.ConnectedAt = time.Unix(ts, 0).UTC()
	} else {
		c.ConnectedAt = parseConnectedSince(fields[7])
	}
	return c
}

// parseV3RoutingLine parses:
//   ROUTING_TABLE,Virtual Address,Common Name,Real Address,Last Ref,Last Ref (time_t)
func parseV3RoutingLine(fields []string) (virtualIP, commonName, realAddress string) {
	if len(fields) < 4 {
		return "", "", ""
	}
	return fields[1], fields[2], fields[3]
}

// parseConnectedSince accepts OpenVPN's textual timestamp, e.g.
//   "Thu May 13 15:00:00 2021"
// Returns zero time if it cannot be parsed.
func parseConnectedSince(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.DateTime,                   // "2006-01-02 15:04:05", as OpenVPN 2.7 writes it
		time.ANSIC,                      // "Mon Jan _2 15:04:05 2006"
		"Mon Jan  2 15:04:05 2006",       // double-space variant
		"Mon Jan 2 15:04:05 2006",
		time.RFC1123,
		time.RFC3339,
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// protocolPrefix matches what OpenVPN 2.6 and later put in front of an address.
var protocolPrefix = regexp.MustCompile(`^(udp|tcp)[46]?(-server|-client)?:`)

// splitHostPort handles both "1.2.3.4:54321" and "[::1]:54321", as well as
// bare hostnames. It is tolerant of missing ports.
func splitHostPort(s string) (host, port string) {
	s = protocolPrefix.ReplaceAllString(strings.TrimSpace(s), "")
	if s == "" {
		return "", ""
	}
	if h, p, err := net.SplitHostPort(s); err == nil {
		return h, p
	}
	return s, ""
}

// FormatAddr is a small helper for log lines and UI output.
func FormatAddr(host, port string) string {
	if port == "" {
		return host
	}
	return fmt.Sprintf("%s:%s", host, port)
}
