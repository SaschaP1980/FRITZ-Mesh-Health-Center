package webui

import (
	"net"
	"net/http"
	"sort"
)

// requestBoundary uses the actual socket destination, never forwarded headers.
func requestBoundary(r *http.Request, port string, localhostOnly bool) string {
	local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || local == nil {
		return "HOST_NOT_ALLOWED"
	}
	destination, localPort, err := net.SplitHostPort(local.String())
	remote, _, remoteErr := net.SplitHostPort(r.RemoteAddr)
	if err != nil || localPort != port {
		return "HOST_NOT_ALLOWED"
	}
	dst, src := net.ParseIP(destination), net.ParseIP(remote)
	if remoteErr != nil || dst.To4() == nil || src.To4() == nil {
		return "NETWORK_NOT_ALLOWED"
	}
	loop := dst.Equal(net.IPv4(127, 0, 0, 1))
	hostOK := r.Host == net.JoinHostPort(destination, port) || (port == "80" && r.Host == destination)
	if loop {
		hostOK = hostOK || r.Host == net.JoinHostPort("localhost", port) || (port == "80" && r.Host == "localhost")
	}
	if !hostOK {
		return "HOST_NOT_ALLOWED"
	}
	if loop {
		if src.Equal(net.IPv4(127, 0, 0, 1)) {
			return ""
		}
		return "NETWORK_NOT_ALLOWED"
	}
	if localhostOnly || !dst.IsPrivate() || !src.IsPrivate() {
		return "NETWORK_NOT_ALLOWED"
	}
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.Equal(dst) && n.Contains(src) {
				return ""
			}
		}
	}
	return "NETWORK_NOT_ALLOWED"
}

func requestOrigin(scheme, host string) string {
	name, port, err := net.SplitHostPort(host)
	if err == nil && ((scheme == "http" && port == "80") || (scheme == "https" && port == "443")) {
		host = name
	}
	return scheme + "://" + host
}

// LANURLs returns current private IPv4 addresses for display, not authorization.
func LANURLs(port string) []string {
	urls := []string{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return urls
	}
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			urls = append(urls, "http://"+net.JoinHostPort(n.IP.String(), port)+"/")
		}
	}
	sort.Strings(urls)
	return urls
}
