package ipallocator

import (
	"fmt"
	"net"
	"sync"
)

type IPAllocator struct {
	subnet    *net.IPNet
	available []net.IP
	mutex     sync.Mutex
}

func incrementIP(ip net.IP) net.IP {
	newIP := copyIP(ip)
	for j := len(newIP) - 1; j >= 0; j-- {
		newIP[j]++
		if newIP[j] > 0 {
			break
		}
	}
	return newIP
}

func copyIP(ip net.IP) net.IP {
	dup := make(net.IP, len(ip))
	copy(dup, ip)
	return dup
}

func NewIPAllocator(subnetCIDR string) (*IPAllocator, error) {
	_, subnet, err := net.ParseCIDR(subnetCIDR)
	if err != nil {
		return nil, fmt.Errorf("invalid subnet CIDR: %v", err)
	}

	allocator := &IPAllocator{
		subnet:    subnet,
		available: []net.IP{},
	}

	// The first one will be reserved as the gateway. Start from x.x.x.2.
	ip := incrementIP(subnet.IP)

	// Generate all available IPs in the subnet. The broadcast address is
	// reserved too: handing it to a guest breaks broadcast traffic.
	broadcast := broadcastIP(subnet)
	for ip := incrementIP(ip); subnet.Contains(ip); ip = incrementIP(ip) {
		if broadcast != nil && ip.Equal(broadcast) {
			continue
		}
		allocator.available = append(allocator.available, copyIP(ip))
	}

	return allocator, nil
}

// broadcastIP returns the IPv4 broadcast address of subnet, or nil for
// IPv6 subnets, which have no broadcast address.
func broadcastIP(subnet *net.IPNet) net.IP {
	ip4 := subnet.IP.To4()
	if ip4 == nil {
		return nil
	}

	mask := subnet.Mask
	if len(mask) == net.IPv6len {
		mask = mask[12:]
	}

	broadcast := copyIP(ip4)
	for i := range broadcast {
		broadcast[i] |= ^mask[i]
	}
	return broadcast
}

func (a *IPAllocator) isReserved(ip net.IP) bool {
	if ip.Equal(a.subnet.IP) || ip.Equal(incrementIP(a.subnet.IP)) {
		return true
	}
	if broadcast := broadcastIP(a.subnet); broadcast != nil && ip.Equal(broadcast) {
		return true
	}
	return false
}

func (a *IPAllocator) AllocateIP() (*net.IPNet, error) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	if len(a.available) == 0 {
		return nil, fmt.Errorf("no available IPs")
	}

	ip := a.available[0]
	a.available = a.available[1:]

	return &net.IPNet{
		IP:   ip,
		Mask: a.subnet.Mask,
	}, nil
}

func (a *IPAllocator) FreeIP(ip net.IP) error {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	if !a.subnet.Contains(ip) {
		return fmt.Errorf("IP %v is not in the subnet", ip)
	}

	if a.isReserved(ip) {
		return fmt.Errorf("IP %v is reserved and cannot be freed", ip)
	}

	for _, availIP := range a.available {
		if availIP.Equal(ip) {
			return fmt.Errorf("IP %v is already in the available pool", ip)
		}
	}

	a.available = append(a.available, copyIP(ip))
	return nil
}

// ClaimIP attempts to claim a specific IP address from the pool.
// Returns error if the IP is already allocated or not in the subnet.
func (a *IPAllocator) ClaimIP(ip net.IP) error {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	if !a.subnet.Contains(ip) {
		return fmt.Errorf("IP %v is not in the subnet", ip)
	}

	for i, availIP := range a.available {
		if availIP.Equal(ip) {
			// Remove this IP from available pool
			a.available = append(a.available[:i], a.available[i+1:]...)
			return nil
		}
	}

	return fmt.Errorf("IP %v is not available: already allocated or reserved", ip)
}
