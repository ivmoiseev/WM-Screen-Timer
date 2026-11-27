package main

import (
	"net"
	"strconv"
)

type NetworkAddress struct {
	Interface string `json:"interface"`
	IP        string `json:"ip"`
	Subnet    string `json:"subnet"`
	URL       string `json:"url"`
}

func networkAddresses(listener *net.TCPAddr, network string) []NetworkAddress {
	addresses := make([]NetworkAddress, 0)
	interfaces, _ := net.Interfaces()
	for _, adapter := range interfaces {
		if adapter.Flags&net.FlagUp == 0 || adapter.Flags&net.FlagLoopback != 0 {
			continue
		}
		assigned, err := adapter.Addrs()
		if err != nil {
			continue
		}
		for _, address := range assigned {
			subnet, ok := address.(*net.IPNet)
			if !ok || !subnet.IP.IsGlobalUnicast() {
				continue
			}
			if !listener.IP.IsUnspecified() && !listener.IP.Equal(subnet.IP) {
				continue
			}
			ipv4 := subnet.IP.To4() != nil
			if (network == "tcp4" && !ipv4) || (network == "tcp6" && ipv4) {
				continue
			}
			prefix := net.IPNet{IP: subnet.IP.Mask(subnet.Mask), Mask: subnet.Mask}
			addresses = append(addresses, NetworkAddress{
				Interface: adapter.Name,
				IP:        subnet.IP.String(),
				Subnet:    prefix.String(),
				URL:       "http://" + net.JoinHostPort(subnet.IP.String(), strconv.Itoa(listener.Port)),
			})
		}
	}
	return addresses
}
