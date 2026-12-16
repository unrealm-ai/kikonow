package service

import "testing"

func TestMCPPrivateCIDRs(t *testing.T) {
	p, err := ParseMCPPrivateCIDRs("10.10.1.1/16,  10.10.0.0/16,fd00::/8", true)
	if err != nil || FormatMCPPrivateCIDRs(p) != "10.10.0.0/16, fd00::/8" {
		t.Fatalf("unexpected normalization: %v, %v", p, err)
	}
	for _, value := range []string{"127.0.0.0/8", "169.254.0.0/16", "0.0.0.0/0", "10.0.0.0/7", "100.64.0.0/10", "fe80::/10", "::/0", "bad"} {
		if _, err := ParseMCPPrivateCIDRs(value, true); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
	if _, err := ParseMCPPrivateCIDRs("0.0.0.0/0", false); err != nil {
		t.Fatal("existing valid legacy CIDR could not migrate")
	}
}
