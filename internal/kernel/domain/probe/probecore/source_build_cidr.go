package probecore

import (
	"context"
	"net"
)

func enumerateCIDRIPs(ipNet *net.IPNet, limit int) ([]string, bool) {
	entries, truncated, _ := enumerateCIDRIPsContext(context.Background(), ipNet, limit)
	return entries, truncated
}

func enumerateCIDRIPsContext(ctx context.Context, ipNet *net.IPNet, limit int) ([]string, bool, error) {
	if limit <= 0 {
		return nil, true, nil
	}
	_, bits := ipNet.Mask.Size()
	current := cloneIPForBits(ipNet.IP, bits)
	entries := make([]string, 0, limit)

	for len(entries) < limit && ipNet.Contains(current) {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		entries = append(entries, current.String())
		if bits == 128 {
			incrementIPv6Network64(current)
		} else {
			incrementIP(current)
		}
	}

	return entries, ipNet.Contains(current), nil
}

func incrementIPv6Network64(ip net.IP) {
	for i := 7; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			return
		}
	}
}

func cloneIPForBits(ip net.IP, bits int) net.IP {
	if bits == 32 {
		return append(net.IP(nil), ip.To4()...)
	}
	return append(net.IP(nil), ip.To16()...)
}

func incrementIP(ip net.IP) {
	for i := len(ip) - 1; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			return
		}
	}
}
