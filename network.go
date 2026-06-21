package main

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
)

func browserURL(addr net.Addr) string {
	host, port := splitAddr(addr)
	if isUnspecifiedHost(host) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func transferURLs(addr net.Addr) []string {
	_, port := splitAddr(addr)
	seen := map[string]bool{}
	var urls []string

	addURL := func(host string) {
		if host == "" {
			return
		}
		url := "http://" + net.JoinHostPort(host, port) + "/mobile.html"
		if !seen[url] {
			seen[url] = true
			urls = append(urls, url)
		}
	}

	for _, host := range lanIPv4Addrs() {
		addURL(host)
	}
	if len(urls) == 0 {
		addURL("127.0.0.1")
	}
	return urls
}

func splitAddr(addr net.Addr) (string, string) {
	if addr == nil {
		return "127.0.0.1", "47990"
	}
	host, port, err := net.SplitHostPort(addr.String())
	if err == nil {
		return strings.Trim(host, "[]"), port
	}
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return "127.0.0.1", "47990"
	}
	host = tcp.IP.String()
	if host == "<nil>" {
		host = "127.0.0.1"
	}
	return host, strconv.Itoa(tcp.Port)
}

func isUnspecifiedHost(host string) bool {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	return host == "" || host == "0.0.0.0" || host == "::" || host == "[::]"
}

func lanIPv4Addrs() []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type candidate struct {
		ip    string
		score int
	}
	var candidates []candidate
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualInterface(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, ok := addrIP(addr)
			if !ok {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil && !ip4.IsLoopback() && !ip4.IsLinkLocalUnicast() {
				candidates = append(candidates, candidate{
					ip:    ip4.String(),
					score: networkScore(iface.Name, ip4),
				})
			}
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})
	out := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, candidate.ip)
	}
	return out
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(name)
	virtualMarkers := []string{
		"docker", "veth", "virtual", "virtualbox", "vmware", "hyper-v",
		"vethernet", "wsl", "loopback", "br-", "bridge", "tap",
	}
	for _, marker := range virtualMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func networkScore(name string, ip net.IP) int {
	lower := strings.ToLower(name)
	score := 0
	if strings.Contains(lower, "wlan") || strings.Contains(lower, "wifi") ||
		strings.Contains(lower, "wireless") || strings.Contains(lower, "wi-fi") {
		score += 80
	}
	if strings.HasPrefix(lower, "en") || strings.Contains(lower, "ethernet") || strings.HasPrefix(lower, "eth") {
		score += 60
	}
	switch {
	case ip[0] == 192 && ip[1] == 168:
		score += 30
	case ip[0] == 10:
		score += 20
	case ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31:
		score += 10
	}
	return score
}

func addrIP(addr net.Addr) (net.IP, bool) {
	switch value := addr.(type) {
	case *net.IPNet:
		return value.IP, true
	case *net.IPAddr:
		return value.IP, true
	default:
		return nil, false
	}
}

func urlForLog(urls []string) string {
	if len(urls) == 0 {
		return ""
	}
	if len(urls) == 1 {
		return urls[0]
	}
	return fmt.Sprintf("%s (+%d)", urls[0], len(urls)-1)
}
