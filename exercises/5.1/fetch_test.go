package main

import (
	"net/netip"
	"testing"
)

func TestPublicIP(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "::1", "::ffff:127.0.0.1", "64:ff9b::a00:1"} {
		t.Run(address, func(t *testing.T) {
			if publicIP(netip.MustParseAddr(address)) {
				t.Fatal("non-public address accepted")
			}
		})
	}
	for _, address := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		t.Run(address, func(t *testing.T) {
			if !publicIP(netip.MustParseAddr(address)) {
				t.Fatal("public address rejected")
			}
		})
	}
}
