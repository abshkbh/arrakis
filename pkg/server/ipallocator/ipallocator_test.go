package ipallocator

import (
	"net"
	"testing"
)

func mustAllocator(t *testing.T, cidr string) *IPAllocator {
	t.Helper()

	a, err := NewIPAllocator(cidr)
	if err != nil {
		t.Fatalf("NewIPAllocator(%q): %v", cidr, err)
	}
	return a
}

func TestPoolExcludesNetworkGatewayAndBroadcast(t *testing.T) {
	a := mustAllocator(t, "192.168.10.0/24")

	// /24 usable guests: .2 through .254 inclusive.
	if got, want := len(a.available), 253; got != want {
		t.Fatalf("pool size = %d, want %d", got, want)
	}
	if got := a.available[0].String(); got != "192.168.10.2" {
		t.Fatalf("first pool IP = %s, want 192.168.10.2 (network .0 and gateway .1 are reserved)", got)
	}
	if got := a.available[len(a.available)-1].String(); got != "192.168.10.254" {
		t.Fatalf("last pool IP = %s, want 192.168.10.254 (broadcast .255 is reserved)", got)
	}

	small := mustAllocator(t, "10.0.0.0/30")
	if got, want := len(small.available), 1; got != want {
		t.Fatalf("/30 pool size = %d, want %d (only .2 is usable)", got, want)
	}
	if got := small.available[0].String(); got != "10.0.0.2" {
		t.Fatalf("/30 pool IP = %s, want 10.0.0.2", got)
	}
}

func TestClaimIPRejectsAllocatedAndReserved(t *testing.T) {
	a := mustAllocator(t, "192.168.10.0/24")

	allocated, err := a.AllocateIP()
	if err != nil {
		t.Fatalf("AllocateIP: %v", err)
	}

	// Claiming an already-allocated IP must fail, not silently succeed:
	// snapshot restore relies on this error to avoid assigning one IP to
	// two guests.
	if err := a.ClaimIP(allocated.IP); err == nil {
		t.Fatalf("ClaimIP(%s) succeeded for an already-allocated IP", allocated.IP)
	}

	// Reserved addresses are never in the pool.
	for _, ip := range []string{"192.168.10.0", "192.168.10.1", "192.168.10.255"} {
		if err := a.ClaimIP(net.ParseIP(ip)); err == nil {
			t.Fatalf("ClaimIP(%s) succeeded for a reserved IP", ip)
		}
	}

	if err := a.ClaimIP(net.ParseIP("203.0.113.9")); err == nil {
		t.Fatal("ClaimIP succeeded for an out-of-subnet IP")
	}

	// A free IP can still be claimed, exactly once.
	free := net.ParseIP("192.168.10.7")
	if err := a.ClaimIP(free); err != nil {
		t.Fatalf("ClaimIP(free IP): %v", err)
	}
	if err := a.ClaimIP(free); err == nil {
		t.Fatal("second ClaimIP of the same IP succeeded")
	}
}

func TestFreeIPRejectsDoubleFreeAndReserved(t *testing.T) {
	a := mustAllocator(t, "192.168.10.0/24")

	allocated, err := a.AllocateIP()
	if err != nil {
		t.Fatalf("AllocateIP: %v", err)
	}

	if err := a.FreeIP(allocated.IP); err != nil {
		t.Fatalf("FreeIP(allocated IP): %v", err)
	}
	// Double-free must not put the same IP in the pool twice, or it would
	// be handed to two guests.
	if err := a.FreeIP(allocated.IP); err == nil {
		t.Fatal("second FreeIP of the same IP succeeded")
	}

	// Reserved addresses must never enter the pool via FreeIP.
	for _, ip := range []string{"192.168.10.0", "192.168.10.1", "192.168.10.255"} {
		if err := a.FreeIP(net.ParseIP(ip)); err == nil {
			t.Fatalf("FreeIP(%s) succeeded for a reserved IP", ip)
		}
	}

	if err := a.FreeIP(net.ParseIP("203.0.113.9")); err == nil {
		t.Fatal("FreeIP succeeded for an out-of-subnet IP")
	}

	// The freed IP is back in the pool and can be claimed again, once.
	if err := a.ClaimIP(allocated.IP); err != nil {
		t.Fatalf("ClaimIP after free: %v", err)
	}
	if err := a.ClaimIP(allocated.IP); err == nil {
		t.Fatal("ClaimIP of the re-claimed IP succeeded")
	}
}
