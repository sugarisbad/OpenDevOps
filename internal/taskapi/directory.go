package taskapi

import (
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// Never proxy to a peer. Cookies are host scoped, even across distinct ports.
func (p *passwords) directory(host string) bool {
	local, _, err := net.SplitHostPort(host)
	if err != nil || len(p.Peers) > 16 {
		return false
	}
	self, err := netip.ParseAddr(local)
	if err != nil {
		return false
	}
	seen := map[netip.Addr]bool{self.Unmap(): true}
	for scope, origin := range p.Peers {
		parts := strings.Split(scope, "/")
		if len(parts) != 3 || parts[0] != p.Tenant || !projectName.MatchString(parts[1]) || !projectName.MatchString(parts[2]) || parts[1] == p.Project && parts[2] == p.Environment {
			return false
		}
		u, e := url.Parse(origin)
		if e != nil || u.Scheme != "https" || origin != "https://"+u.Host {
			return false
		}
		ip, e := netip.ParseAddr(u.Hostname())
		if e != nil || !ip.IsLoopback() || ip.Zone() != "" || ip.Is4In6() || seen[ip] || u.Hostname() != ip.String() {
			return false
		}
		port, e := strconv.ParseUint(u.Port(), 10, 16)
		if e != nil || port == 0 || strconv.FormatUint(port, 10) != u.Port() {
			return false
		}
		seen[ip] = true
	}
	return true
}
