package task

import (
	"bufio"
	"fmt"
	"math/rand"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	defaultInputFile  = "ip.txt"
	maxIPRangeEntries = 1000000
)

func randIPEndWith(num byte) byte {
	if num == 0 { // 对于 /32 这种单独的 IP
		return byte(0)
	}
	return byte(rand.Intn(int(num)))
}

type IPRanges struct {
	testAll bool
	ips     []*net.IPAddr
	mask    string
	firstIP net.IP
	ipNet   *net.IPNet
}

func newIPRanges(testAll bool) *IPRanges {
	return &IPRanges{
		testAll: testAll,
		ips:     make([]*net.IPAddr, 0),
	}
}

// 解析 IP 段，获得 IP、IP 范围、子网掩码
func (r *IPRanges) parseCIDR(ip string) error {
	raw := strings.TrimSpace(ip)
	var prefix netip.Prefix
	if strings.ContainsRune(raw, '/') {
		parsed, err := netip.ParsePrefix(raw)
		if err != nil {
			return fmt.Errorf("ParseCIDR err: %w", err)
		}
		if parsed.Addr().Is4In6() && parsed.Bits() >= 96 {
			parsed = netip.PrefixFrom(parsed.Addr().Unmap(), parsed.Bits()-96)
		}
		prefix = parsed.Masked()
	} else {
		addr, err := netip.ParseAddr(raw)
		if err != nil {
			return fmt.Errorf("ParseCIDR err: %w", err)
		}
		addr = addr.Unmap()
		prefix = netip.PrefixFrom(addr, addr.BitLen())
	}
	if prefix.Bits() == 0 {
		return fmt.Errorf("ParseCIDR err: prefix /0 is not supported: %s", raw)
	}
	r.mask = "/" + strconv.Itoa(prefix.Bits())
	if prefix.Addr().Is4() {
		a4 := prefix.Addr().As4()
		r.firstIP = net.IPv4(a4[0], a4[1], a4[2], a4[3])
		r.ipNet = &net.IPNet{IP: append(net.IP(nil), a4[:]...), Mask: net.CIDRMask(prefix.Bits(), 32)}
		return nil
	}
	a16 := prefix.Addr().As16()
	r.firstIP = append(net.IP(nil), a16[:]...)
	r.ipNet = &net.IPNet{IP: append(net.IP(nil), a16[:]...), Mask: net.CIDRMask(prefix.Bits(), 128)}
	return nil
}

func (r *IPRanges) appendIPv4(d byte) {
	r.appendIP(net.IPv4(r.firstIP[12], r.firstIP[13], r.firstIP[14], d))
}

func (r *IPRanges) appendIP(ip net.IP) {
	r.ips = append(r.ips, &net.IPAddr{IP: ip})
}

// 返回第四段 ip 的最小值及可用数目
func (r *IPRanges) getIPRange() (minIP, hosts byte) {
	minIP = r.firstIP[15] & r.ipNet.Mask[3] // IP 第四段最小值

	// 根据子网掩码获取主机数量
	m := net.IPv4Mask(255, 255, 255, 255)
	for i, v := range r.ipNet.Mask {
		m[i] ^= v
	}
	total, _ := strconv.ParseInt(m.String(), 16, 32) // 总可用 IP 数
	if total > 255 {                                 // 矫正 第四段 可用 IP 数
		hosts = 255
		return
	}
	hosts = byte(total)
	return
}

func (r *IPRanges) chooseIPv4() error {
	if r.mask == "/32" { // 单个 IP 则无需随机，直接加入自身即可
		if len(r.ips) >= maxIPRangeEntries {
			return fmt.Errorf("ParseCIDR err: IP range exceeds %d entries", maxIPRangeEntries)
		}
		r.appendIP(r.firstIP)
		return nil
	}
	minIP, hosts := r.getIPRange()    // 返回第四段 IP 的最小值及可用数目
	for r.ipNet.Contains(r.firstIP) { // 只要该 IP 没有超出 IP 网段范围，就继续循环随机
		if r.testAll { // 如果是测速全部 IP
			for i := 0; i <= int(hosts); i++ { // 遍历 IP 最后一段最小值到最大值
				if len(r.ips) >= maxIPRangeEntries {
					return fmt.Errorf("ParseCIDR err: IP range exceeds %d entries", maxIPRangeEntries)
				}
				r.appendIPv4(byte(i) + minIP)
			}
		} else { // 随机 IP 的最后一段 0.0.0.X
			if len(r.ips) >= maxIPRangeEntries {
				return fmt.Errorf("ParseCIDR err: IP range exceeds %d entries", maxIPRangeEntries)
			}
			r.appendIPv4(minIP + randIPEndWith(hosts))
		}
		r.firstIP[14]++ // 0.0.(X+1).X
		if r.firstIP[14] == 0 {
			r.firstIP[13]++ // 0.(X+1).X.X
			if r.firstIP[13] == 0 {
				r.firstIP[12]++ // (X+1).X.X.X
				if r.firstIP[12] == 0 {
					break
				}
			}
		}
	}
	return nil
}

func (r *IPRanges) chooseIPv6() error {
	if r.mask == "/128" { // 单个 IP 则无需随机，直接加入自身即可
		if len(r.ips) >= maxIPRangeEntries {
			return fmt.Errorf("ParseCIDR err: IP range exceeds %d entries", maxIPRangeEntries)
		}
		r.appendIP(r.firstIP)
		return nil
	}
	for i := 8; i < net.IPv6len; i++ {
		randomHost := randIPEndWith(255)
		r.firstIP[i] = (r.firstIP[i] & r.ipNet.Mask[i]) | (randomHost &^ r.ipNet.Mask[i])
	}

	for r.ipNet.Contains(r.firstIP) {
		if len(r.ips) >= maxIPRangeEntries {
			return fmt.Errorf("ParseCIDR err: IP range exceeds %d entries", maxIPRangeEntries)
		}
		targetIP := append(net.IP(nil), r.firstIP...)
		r.appendIP(targetIP)

		wrapped := true
		for i := 7; i >= 0; i-- {
			previous := r.firstIP[i]
			r.firstIP[i] += byte(rand.Intn(255) + 1)
			if r.firstIP[i] >= previous {
				wrapped = false
				break
			}
		}
		if wrapped {
			break
		}
	}
	return nil
}

func loadIPRangesConfig(config Config) ([]*net.IPAddr, error) {
	ranges := newIPRanges(config.TestAll)
	appendRange := func(raw string) error {
		if err := ranges.parseCIDR(raw); err != nil { // 解析 IP 段，获得 IP、IP 范围、子网掩码
			return err
		}
		if ranges.ipNet.IP.To4() != nil { // 生成要测速的所有 IPv4 / IPv6 地址（单个/随机/全部）
			return ranges.chooseIPv4()
		}
		return ranges.chooseIPv6()
	}
	if config.IPText != "" { // 从参数中获取 IP 段数据
		IPs := strings.SplitSeq(config.IPText, ",") // 以逗号分隔为数组并循环遍历
		for IP := range IPs {
			IP = strings.TrimSpace(IP) // 去除首尾的空白字符（空格、制表符、换行符等）
			if IP == "" {              // 跳过空的（即开头、结尾或连续多个 ,, 的情况）
				continue
			}
			if err := appendRange(IP); err != nil {
				return nil, err
			}
		}
	} else { // 从文件中获取 IP 段数据
		if config.IPFile == "" {
			config.IPFile = defaultInputFile
		}
		file, err := os.Open(config.IPFile)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.Text("读取 IP 数据文件失败", "Failed to read IP data file"), err)
		}
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() { // 循环遍历文件每一行
			line := strings.TrimSpace(scanner.Text()) // 去除首尾的空白字符（空格、制表符、换行符等）
			if line == "" {                           // 跳过空行
				continue
			}
			if err := appendRange(line); err != nil {
				return nil, err
			}
		}
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.Text("读取 IP 数据文件失败", "Failed to read IP data file"), err)
		}
	}
	return ranges.ips, nil
}
