package sub

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// RoutingExports are the Happ routing profile re-shaped for clients that take
// routing only by manual import (v2rayNG/v2rayN rules, v2RayTun profile).
type RoutingExports struct {
	V2rayNGRules    string `json:"v2rayngRules"`
	V2RayTunProfile string `json:"v2raytunProfile"`
}

type exportRule struct {
	name        string
	outboundTag string
	key         string // "domain" or "ip"
	values      []string
}

const exportFinalPort = "0-65535"

// exportRuleNamespace seeds the deterministic v2RayTun ids, so re-exporting an
// unchanged profile yields byte-identical output users can diff.
var exportRuleNamespace = uuid.MustParse("6f1c2b8e-4b7a-4d1e-9c55-3a2d7e0f8b11")

func routingExportRules(spec jsonRoutingSpec) []exportRule {
	groups := map[string][]exportRule{
		"block": {
			{"Block domains", "block", "domain", spec.BlockSites},
			{"Block IP", "block", "ip", spec.BlockIp},
		},
		"direct": {
			{"Direct domains", "direct", "domain", spec.DirectSites},
			{"Direct IP", "direct", "ip", spec.DirectIp},
		},
		"proxy": {
			{"Proxy domains", "proxy", "domain", spec.ProxySites},
			{"Proxy IP", "proxy", "ip", spec.ProxyIp},
		},
	}
	var rules []exportRule
	for _, group := range routeOrderGroups(spec.RouteOrder) {
		for _, rule := range groups[group] {
			rule.values = nonBlank(rule.values)
			if len(rule.values) > 0 {
				rules = append(rules, rule)
			}
		}
	}
	return rules
}

func nonBlank(list []string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func exportFinalOutbound(spec jsonRoutingSpec) string {
	if strings.EqualFold(strings.TrimSpace(spec.GlobalProxy), "false") {
		return "direct"
	}
	return "proxy"
}

// buildRoutingExports returns ok=false for an empty profile: an export of only
// the catch-all rule would silently replace a user's own routing.
func buildRoutingExports(spec jsonRoutingSpec) (RoutingExports, bool) {
	rules := routingExportRules(spec)
	if len(rules) == 0 {
		return RoutingExports{}, false
	}
	final := exportFinalOutbound(spec)

	ngRules := make([]map[string]any, 0, len(rules)+1)
	for _, rule := range rules {
		ngRules = append(ngRules, map[string]any{
			"remarks": rule.name, "outboundTag": rule.outboundTag, rule.key: rule.values, "enabled": true,
		})
	}
	ngRules = append(ngRules, map[string]any{
		"remarks": "Final", "outboundTag": final, "port": exportFinalPort, "enabled": true,
	})
	ngJSON, err := json.MarshalIndent(ngRules, "", "  ")
	if err != nil {
		return RoutingExports{}, false
	}

	tunRules := make([]map[string]any, 0, len(rules)+1)
	for _, rule := range rules {
		entry := map[string]any{
			"__name__": rule.name, "id": exportRuleID(rule.name), "outboundTag": rule.outboundTag,
			"type": "field", "domain": []string{}, "ip": []string{},
		}
		entry[rule.key] = rule.values
		tunRules = append(tunRules, entry)
	}
	tunRules = append(tunRules, map[string]any{
		"__name__": "Final", "id": exportRuleID("Final"), "outboundTag": final,
		"type": "field", "domain": []string{}, "ip": []string{}, "port": exportFinalPort,
	})
	name := "VPN routing"
	profile := map[string]any{
		"domainStrategy": "IPIfNonMatch",
		"id":             exportRuleID(name),
		"balancers":      []any{},
		"domainMatcher":  "hybrid",
		"name":           name,
		"rules":          tunRules,
	}
	tunJSON, err := json.Marshal(profile)
	if err != nil {
		return RoutingExports{}, false
	}
	return RoutingExports{
		V2rayNGRules:    string(ngJSON),
		V2RayTunProfile: base64.StdEncoding.EncodeToString(tunJSON),
	}, true
}

func exportRuleID(name string) string {
	return uuid.NewSHA1(exportRuleNamespace, []byte(name)).String()
}

// routingExportsFor derives the exports from the Happ routing setting; a blank,
// remote-but-uncached or invalid source yields none.
func routingExportsFor(happRoutingRules string) (RoutingExports, bool) {
	if strings.TrimSpace(happRoutingRules) == "" {
		return RoutingExports{}, false
	}
	spec, _, err := parseJsonRoutingSpec(happRoutingRules)
	if err != nil {
		return RoutingExports{}, false
	}
	return buildRoutingExports(spec)
}

// incyRoutingFromHapp re-wraps the Happ profile as an INCY deeplink, which
// carries the same base64 JSON payload; "" when the source is unusable.
func incyRoutingFromHapp(happRoutingRules string) string {
	resolved, _, err := resolveRoutingSource(remoteRoutingHapp, happRoutingRules)
	if err != nil {
		return ""
	}
	resolved = strings.TrimSpace(resolved)
	if _, payload, ok := cutAnyPrefix(resolved, []string{happRoutingOnAddPrefix, happRoutingAddPrefix}); ok {
		if _, err := decodeRoutingBase64(payload); err != nil {
			return ""
		}
		return incyRoutingOnAddPrefix + payload
	}
	if strings.HasPrefix(resolved, "{") {
		compact, err := validateAndCompactJSONObject([]byte(resolved))
		if err != nil {
			return ""
		}
		return incyRoutingOnAddPrefix + base64.StdEncoding.EncodeToString(compact)
	}
	return ""
}

const incyRoutingOnAddPrefix = "incy://routing/onadd/"
