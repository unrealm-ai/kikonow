package service

import (
	"net/netip"
	"strings"
)

type MCPNetworkSettings struct {
	Version      int64  `json:"version"`
	PrivateCIDRs string `json:"private_cidrs"`
}

type MCPNetworkSettingsPatch struct {
	Version      int64   `json:"expected_version"`
	PrivateCIDRs *string `json:"private_cidrs"`
}

func ParseMCPPrivateCIDRs(value string, privateOnly bool) ([]netip.Prefix, error) {
	if privateOnly && len(value) > 4096 {
		return nil, Fail("invalid_mcp_private_cidrs", 400, "MCP 私网 CIDR 列表过长")
	}
	ranges := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("fc00::/7")}
	seen := map[netip.Prefix]bool{}
	var result []netip.Prefix
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, Fail("invalid_mcp_private_cidrs", 400, "请输入有效的 CIDR")
		}
		prefix = prefix.Masked()
		if privateOnly {
			valid := false
			for _, r := range ranges {
				valid = valid || (r.Contains(prefix.Addr()) && r.Bits() <= prefix.Bits())
			}
			if !valid {
				return nil, Fail("invalid_mcp_private_cidrs", 400, "仅允许私网 CIDR")
			}
		}
		if !seen[prefix] {
			result = append(result, prefix)
			seen[prefix] = true
		}
	}
	return result, nil
}

func FormatMCPPrivateCIDRs(prefixes []netip.Prefix) string {
	values := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		values = append(values, p.String())
	}
	return strings.Join(values, ", ")
}
