package dashboard

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"bridge-core/internal/model"
)

func TestBuildXUIOverviewClientTrafficResetSettings(t *testing.T) {
	snapshot := model.AgentSnapshot{XUI: &model.XUISnapshot{Inbounds: []map[string]any{{
		"id": 7, "protocol": "vless", "settings": `{"clients":[{"email":"native","enable":true,"trafficReset":"monthly","trafficResetDay":15,"totalGB":100},{"email":"legacy","enable":true}]}`,
	}}}}
	clients := BuildXUIOverview(snapshot).Clients
	byEmail := make(map[string]model.XUIClientView)
	for _, client := range clients {
		byEmail[client.Email] = client
	}
	native := byEmail["native"]
	if len(clients) != 2 || !native.TrafficResetSupported || native.TrafficReset != "monthly" || native.TrafficResetDay != 15 || native.TotalGB != 100 || byEmail["legacy"].TrafficResetSupported {
		t.Fatal("native reset settings or legacy capability were not projected correctly")
	}
}

func TestBuildXUIOverview(t *testing.T) {
	reportedAt := time.Date(2026, 5, 3, 3, 0, 0, 0, time.UTC)
	lastOnline := reportedAt.Add(-2 * time.Minute).UnixMilli()

	snapshot := model.AgentSnapshot{
		AgentID:    "agent-1",
		AgentName:  "hk-vps",
		ReportedAt: reportedAt,
		Summary: model.VPSSummary{
			Hostname:      "vps-01",
			PublicIPv4:    "1.1.1.1",
			InboundCount:  1,
			OutboundCount: 2,
		},
		XUI: &model.XUISnapshot{
			CollectedAt: reportedAt,
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-vless",
					"remark":   "HK-01",
					"protocol": "vless",
					"port":     443,
					"enable":   true,
					"settings": `{"clients":[{"email":"alice@example.com","enable":true,"comment":"Alice","subId":"sub-a"},{"email":"bob@example.com","enable":true}]}`,
					"clientStats": []map[string]any{
						{"email": "alice@example.com", "enable": true, "up": 100, "down": 200, "allTime": 300, "lastOnline": lastOnline},
						{"email": "bob@example.com", "enable": true, "up": 10, "down": 20, "allTime": 30, "lastOnline": 0},
					},
				},
			},
			Outbounds: []map[string]any{
				{"tag": "direct", "protocol": "freedom"},
				{"tag": "relay-hk", "protocol": "vless", "settings": map[string]any{
					"vnext": []map[string]any{
						{"address": "relay.example.com", "port": 8443},
					},
				}},
			},
			OutboundTraffic: []map[string]any{
				{"tag": "relay-hk", "up": 500, "down": 1000, "total": 1500},
			},
			RoutingRules: []map[string]any{
				{"type": "field", "user": []string{"alice@example.com"}, "outboundTag": "relay-hk"},
				{"type": "field", "inboundTag": []string{"in-vless"}, "outboundTag": "direct"},
				{"type": "field", "outboundTag": "blocked", "protocol": []string{"bittorrent"}},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil {
		t.Fatalf("expected overview")
	}
	if overview.NodeCount != 1 {
		t.Fatalf("expected 1 node, got %d", overview.NodeCount)
	}
	if overview.ClientCount != 2 {
		t.Fatalf("expected 2 clients, got %d", overview.ClientCount)
	}
	if overview.OnlineClientCount != 1 {
		t.Fatalf("expected 1 online client, got %d", overview.OnlineClientCount)
	}
	if got := overview.Nodes[0].Route.OutboundTag; got != "direct" {
		t.Fatalf("expected inbound route direct, got %q", got)
	}
	if got := overview.Nodes[0].Route.RuleIndex; got != 2 {
		t.Fatalf("expected inbound route rule 2, got %d", got)
	}
	if got := overview.Outbounds[1].Target; got != "relay.example.com:8443" {
		t.Fatalf("unexpected outbound target %q", got)
	}

	clientByEmail := make(map[string]model.XUIClientView, len(overview.Clients))
	for _, client := range overview.Clients {
		clientByEmail[client.Email] = client
	}

	if got := clientByEmail["alice@example.com"].Route.OutboundTag; got != "relay-hk" {
		t.Fatalf("expected alice route relay-hk, got %q", got)
	}
	if got := clientByEmail["alice@example.com"].Route.MatchScope; got != "user" {
		t.Fatalf("expected alice scope user, got %q", got)
	}
	if got := clientByEmail["bob@example.com"].Route.OutboundTag; got != "direct" {
		t.Fatalf("expected bob route direct, got %q", got)
	}
	if got := len(clientByEmail["bob@example.com"].Route.GlobalRuleIndexes); got != 1 {
		t.Fatalf("expected bob to expose 1 global rule, got %d", got)
	}
}

func TestBuildXUIOverviewNormalizesOutboundTrafficShapes(t *testing.T) {
	reportedAt := time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC)
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-outbound-traffic",
		ReportedAt: reportedAt,
		XUI: &model.XUISnapshot{
			CollectedAt: reportedAt,
			Inbounds: []map[string]any{
				{"id": 1, "tag": "entry", "remark": "Entry", "protocol": "vless", "port": 443, "settings": `{"clients":[]}`},
			},
			Outbounds: []map[string]any{
				{"tag": "direct", "protocol": "freedom"},
				{"tag": "relay-hk", "protocol": "vless"},
				{"tag": "relay-sg", "protocol": "vmess"},
			},
			OutboundTraffic: []map[string]any{
				{"name": "outbound>>>direct>>>traffic>>>uplink", "value": int64(100)},
				{"name": "outbound>>>direct>>>traffic>>>downlink", "value": int64(250)},
				{"outboundTag": "relay-hk", "uplink": int64(300), "downlink": int64(700), "allTime": int64(1000)},
				{"outbound_tag": "relay-sg", "up": int64(50), "down": int64(75)},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil {
		t.Fatalf("expected overview")
	}
	byTag := map[string]model.XUIOutboundView{}
	for _, outbound := range overview.Outbounds {
		byTag[outbound.Tag] = outbound
	}
	if got := byTag["direct"].Up; got != 100 {
		t.Fatalf("expected direct up 100, got %d", got)
	}
	if got := byTag["direct"].Down; got != 250 {
		t.Fatalf("expected direct down 250, got %d", got)
	}
	if got := byTag["direct"].Total; got != 350 {
		t.Fatalf("expected direct total 350, got %d", got)
	}
	if got := byTag["relay-hk"].Total; got != 1000 {
		t.Fatalf("expected relay-hk total 1000, got %d", got)
	}
	if got := byTag["relay-sg"].Total; got != 125 {
		t.Fatalf("expected relay-sg total 125, got %d", got)
	}
}

func TestBuildXUIOverviewFallsBackToClientTrafficForMissingOutboundStats(t *testing.T) {
	reportedAt := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	overview := BuildXUIOverview(model.AgentSnapshot{
		AgentID:    "agent-outbound-fallback",
		ReportedAt: reportedAt,
		XUI: &model.XUISnapshot{
			CollectedAt: reportedAt,
			Inbounds: []map[string]any{{
				"id": 1, "tag": "entry", "protocol": "vless", "enable": true,
				"settings": `{"clients":[{"id":"uuid-a","email":"alice@example.com","enable":true},{"id":"uuid-b","email":"bob@example.com","enable":true}]}`,
				"clientStats": []map[string]any{
					{"email": "alice@example.com", "enable": true, "up": int64(100), "down": int64(200), "allTime": int64(300)},
					{"email": "bob@example.com", "enable": true, "up": int64(10), "down": int64(20), "allTime": int64(30)},
				},
			}},
			Outbounds: []map[string]any{
				{"tag": "direct", "protocol": "freedom"},
				{"tag": "VN-002", "protocol": "vless", "settings": map[string]any{"address": "180.93.255.46", "port": 21792}},
			},
			OutboundTraffic: []map[string]any{{"tag": "VN-002", "up": int64(0), "down": int64(0), "total": int64(0)}},
			RoutingRules:    []map[string]any{{"type": "field", "user": []string{"alice@example.com"}, "outboundTag": "VN-002"}},
		},
	})
	if overview == nil {
		t.Fatal("expected overview")
	}
	byTag := make(map[string]model.XUIOutboundView, len(overview.Outbounds))
	for _, outbound := range overview.Outbounds {
		byTag[outbound.Tag] = outbound
	}
	if got := byTag["VN-002"]; got.Up != 100 || got.Down != 200 || got.Total != 300 {
		t.Fatalf("expected VN-002 traffic from routed client, got %#v", got)
	}
	if got := byTag["direct"]; got.Up != 10 || got.Down != 20 || got.Total != 30 {
		t.Fatalf("expected direct traffic from unmatched client, got %#v", got)
	}
}

func TestBuildXUIOverviewUsesDefaultOutbound(t *testing.T) {
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-2",
		ReportedAt: time.Now().UTC(),
		XUI: &model.XUISnapshot{
			CollectedAt: time.Now().UTC(),
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-trojan",
					"remark":   "JP-01",
					"protocol": "trojan",
					"settings": `{"clients":[{"email":"user@example.com","enable":true}]}`,
				},
			},
			Outbounds: []map[string]any{
				{"tag": "direct", "protocol": "freedom"},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil {
		t.Fatalf("expected overview")
	}
	if got := overview.Clients[0].Route.MatchScope; got != "default" {
		t.Fatalf("expected default route scope, got %q", got)
	}
	if got := overview.Clients[0].Route.OutboundTag; got != "direct" {
		t.Fatalf("expected default outbound direct, got %q", got)
	}
}

func TestBuildXUIOverviewImportURLUsesConfiguredDomain(t *testing.T) {
	now := time.Now().UTC()
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-import-domain",
		ReportedAt: now,
		XUI: &model.XUISnapshot{
			CollectedAt: now,
			Certificates: []model.XUILocalCertificate{
				{
					ID:       "domain-cert",
					Name:     "cert",
					Subject:  "cert.example.com",
					DNSNames: []string{"cert.example.com"},
				},
			},
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-vless",
					"remark":   "Entry",
					"protocol": "vless",
					"port":     443,
					"settings": `{"clients":[{"email":"user@example.com","enable":true,"id":"11111111-1111-1111-1111-111111111111"}]}`,
				},
			},
		},
	}

	entry := model.AgentEntryConfig{
		ImportDomain: "links.example.com",
		Connection:   model.EntryConnectionConfig{PublicAccess: "direct", IXEnabled: true, IXInternalAddress: "ix.example.com"},
	}
	overview := BuildXUIOverviewWithOptions(snapshot, XUIOverviewOptions{Entry: entry})
	if overview == nil || len(overview.Clients) != 1 {
		t.Fatalf("expected overview client")
	}
	parsed := mustParseURL(t, overview.Clients[0].ImportURL)
	if got := parsed.Hostname(); got != "links.example.com" {
		t.Fatalf("expected configured import domain, got %q", got)
	}
	for _, publicAccess := range []string{"direct", "none"} {
		entry.Connection.PublicAccess = publicAccess
		entry.ImportDomain = "IX.EXAMPLE.COM."
		result := BuildXUIOverviewWithOptions(snapshot, XUIOverviewOptions{Entry: entry})
		client := result.Clients[0]
		if client.ImportURL != "" || client.ShadowrocketImportURL != "" ||
			result.Nodes[0].IXExportEndpoint == nil || result.Nodes[0].IXExportEndpoint.Address != "ix.example.com" {
			t.Fatalf("%s: expected internal IX endpoint and no client URL: %+v", publicAccess, client)
		}
		payload, err := json.Marshal(client)
		if err != nil || strings.Contains(string(payload), "ix_import_url") || strings.Contains(string(payload), "ix_shadowrocket_import_url") {
			t.Fatalf("%s: unexpected client export fields: %s, %v", publicAccess, payload, err)
		}
	}
}

func TestBuildXUIOverviewSupportsHTTPAccounts(t *testing.T) {
	now := time.Now().UTC()
	snapshot := model.AgentSnapshot{
		AgentID:    "http-agent",
		ReportedAt: now,
		XUI: &model.XUISnapshot{
			CollectedAt: now,
			Inbounds: []map[string]any{{
				"id":       8,
				"tag":      "http-18080",
				"remark":   "HTTP Proxy",
				"protocol": "http",
				"port":     18080,
				"enable":   true,
				"settings": `{"accounts":[{"user":"proxy-user","pass":"p@ss:word"}],"allowTransparent":false}`,
			}},
		},
	}

	overview := BuildXUIOverviewWithOptions(snapshot, XUIOverviewOptions{Entry: model.AgentEntryConfig{ImportDomain: "proxy.example.com"}})
	if overview == nil || len(overview.Clients) != 1 {
		t.Fatalf("expected one HTTP account, got %#v", overview)
	}
	client := overview.Clients[0]
	if client.Protocol != "http" || client.Email != "proxy-user" || client.AuthUUID != "proxy-user" || client.AuthPassword != "p@ss:word" || !client.Enabled {
		t.Fatalf("unexpected HTTP account client: %#v", client)
	}
	parsed := mustParseURL(t, client.ImportURL)
	password, hasPassword := parsed.User.Password()
	if parsed.Scheme != "http" || parsed.Host != "proxy.example.com:18080" || parsed.User.Username() != "proxy-user" || !hasPassword || password != "p@ss:word" {
		t.Fatalf("unexpected HTTP import URL %q", client.ImportURL)
	}
}

func TestBuildXUIOverviewImportURLDefaultsToDomainCertificate(t *testing.T) {
	now := time.Now().UTC()
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-import-cert",
		ReportedAt: now,
		XUI: &model.XUISnapshot{
			CollectedAt: now,
			Certificates: []model.XUILocalCertificate{
				{ID: "ip-cert", Subject: "203.0.113.10"},
				{ID: "wildcard-cert", Subject: "*.example.com", DNSNames: []string{"*.example.com"}},
				{ID: "domain-cert", Subject: "edge.example.com", DNSNames: []string{"edge.example.com"}},
			},
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-vless",
					"remark":   "Entry",
					"protocol": "vless",
					"port":     443,
					"settings": `{"clients":[{"email":"user@example.com","enable":true,"id":"11111111-1111-1111-1111-111111111111"}]}`,
				},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil || len(overview.Clients) != 1 {
		t.Fatalf("expected overview client")
	}
	if got := len(overview.Certificates); got != 2 {
		t.Fatalf("expected IP-only cert to be filtered, got %d", got)
	}
	parsed := mustParseURL(t, overview.Clients[0].ImportURL)
	if got := parsed.Hostname(); got != "edge.example.com" {
		t.Fatalf("expected first connectable certificate domain, got %q", got)
	}
}

func TestBuildXUIOverviewImportURLFallsBackToPublicIP(t *testing.T) {
	now := time.Now().UTC()
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-no-domain",
		ReportedAt: now,
		Summary: model.VPSSummary{
			PublicIPv4: "203.0.113.10",
		},
		XUI: &model.XUISnapshot{
			BaseURL:     "https://203.0.113.10:2053",
			CollectedAt: now,
			Certificates: []model.XUILocalCertificate{
				{ID: "ip-cert", Subject: "203.0.113.10"},
			},
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-vless",
					"remark":   "Entry",
					"protocol": "vless",
					"listen":   "203.0.113.10",
					"port":     443,
					"settings": `{"clients":[{"email":"user@example.com","enable":true,"id":"11111111-1111-1111-1111-111111111111"}]}`,
				},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil || len(overview.Clients) != 1 {
		t.Fatalf("expected overview client")
	}
	parsed := mustParseURL(t, overview.Clients[0].ImportURL)
	if got := parsed.Hostname(); got != "203.0.113.10" {
		t.Fatalf("expected public IP fallback, got %q from %q", got, overview.Clients[0].ImportURL)
	}
	if got := len(overview.Certificates); got != 0 {
		t.Fatalf("expected IP-only cert to be filtered, got %d", got)
	}
}

func TestBuildXUIOverviewImportURLAllowsConfiguredIP(t *testing.T) {
	now := time.Now().UTC()
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-import-ip",
		ReportedAt: now,
		XUI: &model.XUISnapshot{
			CollectedAt: now,
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-vless",
					"remark":   "Entry",
					"protocol": "vless",
					"port":     443,
					"settings": `{"clients":[{"email":"user@example.com","enable":true,"id":"11111111-1111-1111-1111-111111111111"}]}`,
				},
			},
		},
	}

	overview := BuildXUIOverviewWithOptions(snapshot, XUIOverviewOptions{Entry: model.AgentEntryConfig{ImportDomain: "https://198.51.100.20:8443/path"}})
	if overview == nil || len(overview.Clients) != 1 {
		t.Fatalf("expected overview client")
	}
	parsed := mustParseURL(t, overview.Clients[0].ImportURL)
	if got := parsed.Hostname(); got != "198.51.100.20" {
		t.Fatalf("expected configured IP import host, got %q", got)
	}
}

func TestBuildXUIOverviewPrefersDirectAsDefaultOutbound(t *testing.T) {
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-direct-default",
		ReportedAt: time.Now().UTC(),
		XUI: &model.XUISnapshot{
			CollectedAt: time.Now().UTC(),
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-vless",
					"remark":   "HK-01",
					"protocol": "vless",
					"settings": `{"clients":[{"email":"user@example.com","enable":true}]}`,
				},
			},
			Outbounds: []map[string]any{
				{"tag": "blocked", "protocol": "blackhole"},
				{"tag": "direct", "protocol": "freedom"},
			},
			RoutingRules: []map[string]any{
				{"type": "field", "protocol": []string{"bittorrent"}, "outboundTag": "blocked"},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil {
		t.Fatalf("expected overview")
	}
	if got := overview.Clients[0].Route.MatchScope; got != "default" {
		t.Fatalf("expected default route scope, got %q", got)
	}
	if got := overview.Clients[0].Route.OutboundTag; got != "direct" {
		t.Fatalf("expected unmatched client route to default direct, got %q", got)
	}
	directMarkedDefault := false
	for _, outbound := range overview.Outbounds {
		if outbound.Tag == "direct" && outbound.IsDefault {
			directMarkedDefault = true
			break
		}
	}
	if !directMarkedDefault {
		t.Fatalf("expected direct outbound to be marked as default: %#v", overview.Outbounds)
	}
}

func TestBuildXUIOverviewAddsImplicitDirectOutbound(t *testing.T) {
	now := time.Now().UTC()
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-implicit-direct",
		ReportedAt: now,
		XUI: &model.XUISnapshot{
			CollectedAt: now,
			Inbounds: []map[string]any{
				{
					"id":       1,
					"tag":      "in-vless",
					"remark":   "Entry",
					"protocol": "vless",
					"settings": `{"clients":[{"email":"user@example.com","enable":true}]}`,
				},
			},
			Outbounds: []map[string]any{},
			OutboundTraffic: []map[string]any{
				{"tag": "direct", "up": 10, "down": 20, "total": 30},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil {
		t.Fatalf("expected overview")
	}
	if got := len(overview.Outbounds); got != 1 {
		t.Fatalf("expected implicit direct outbound, got %d: %#v", got, overview.Outbounds)
	}
	if got := overview.Outbounds[0].Tag; got != "direct" {
		t.Fatalf("expected direct outbound, got %q", got)
	}
	if got := overview.Outbounds[0].Protocol; got != "freedom" {
		t.Fatalf("expected freedom protocol, got %q", got)
	}
	if !overview.Outbounds[0].IsDefault {
		t.Fatalf("expected implicit direct to be default: %#v", overview.Outbounds[0])
	}
	if got := overview.Outbounds[0].Total; got != int64(30) {
		t.Fatalf("expected direct traffic to be preserved, got %d", got)
	}
	if got := overview.Clients[0].Route.OutboundTag; got != "direct" {
		t.Fatalf("expected client default route direct, got %q", got)
	}
}

func TestBuildXUIOverviewParsesFlatVLESSOutbound(t *testing.T) {
	now := time.Now().UTC()
	snapshot := model.AgentSnapshot{
		AgentID:    "agent-flat",
		ReportedAt: now,
		XUI: &model.XUISnapshot{
			CollectedAt: now,
			Outbounds: []map[string]any{
				{
					"tag":      "relay-flat",
					"protocol": "vless",
					"settings": map[string]any{
						"address": "relay.example.com",
						"port":    20108,
						"id":      "11111111-1111-1111-1111-111111111111",
					},
				},
			},
		},
	}

	overview := BuildXUIOverview(snapshot)
	if overview == nil {
		t.Fatalf("expected overview")
	}
	if got := overview.Outbounds[0].Target; got != "relay.example.com:20108" {
		t.Fatalf("unexpected outbound target %q", got)
	}
	if got := overview.Outbounds[0].Address; got != "relay.example.com" {
		t.Fatalf("unexpected outbound address %q", got)
	}
	if got := overview.Outbounds[0].Port; got != 20108 {
		t.Fatalf("unexpected outbound port %d", got)
	}
	if len(overview.Outbounds[0].AuthKeys) == 0 {
		t.Fatalf("expected outbound auth keys")
	}
}

func TestBuildVMessImportURLMatchesXUIShape(t *testing.T) {
	link := buildVMessImportURL(inboundRecord{
		importHost: "hkvm.kynbbz.top",
		view: model.XUINodeView{
			Remark:   "临时",
			Port:     47770,
			Protocol: "vmess",
			Network:  "tcp",
			Security: "none",
		},
	}, clientConfig{
		email:    "vdxjk2ug",
		authUUID: "0b1f720d-fdff-4a55-8fcb-4e62cf555278",
		security: "auto",
	})
	if link == "" {
		t.Fatalf("expected vmess link")
	}
	const prefix = "vmess://"
	if len(link) <= len(prefix) || link[:len(prefix)] != prefix {
		t.Fatalf("unexpected vmess link %q", link)
	}
	body, err := base64.StdEncoding.DecodeString(link[len(prefix):])
	if err != nil {
		t.Fatalf("decode vmess payload: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("unmarshal vmess payload: %v", err)
	}
	if got := payload["ps"]; got != "临时-vdxjk2ug" {
		t.Fatalf("unexpected ps %#v", got)
	}
	if got := payload["tls"]; got != "none" {
		t.Fatalf("unexpected tls %#v", got)
	}
	if got := payload["port"]; got != float64(47770) {
		t.Fatalf("unexpected port %#v", got)
	}
	if _, ok := payload["aid"]; ok {
		t.Fatalf("did not expect aid when alterId is zero")
	}
}

func TestBuildVLESSImportURLMatchesXUIShape(t *testing.T) {
	link := buildVLESSImportURL(inboundRecord{
		importHost:      "hkvm.kynbbz.top",
		vlessEncryption: "none",
		view:            testNode("vless"),
	}, clientConfig{
		email:    "alice",
		authUUID: "11111111-1111-1111-1111-111111111111",
	})
	parsed := mustParseURL(t, link)
	if parsed.Scheme != "vless" || parsed.User.Username() != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected vless authority %q", link)
	}
	if parsed.Host != "hkvm.kynbbz.top:47770" {
		t.Fatalf("unexpected host %q", parsed.Host)
	}
	query := parsed.Query()
	assertQuery(t, query, "type", "tcp")
	assertQuery(t, query, "encryption", "none")
	assertQuery(t, query, "security", "none")
	if got := parsed.Fragment; got != "临时-alice" {
		t.Fatalf("unexpected fragment %q", got)
	}
}

func TestBuildTrojanImportURLMatchesXUIShape(t *testing.T) {
	link := buildTrojanImportURL(inboundRecord{
		importHost: "hkvm.kynbbz.top",
		view:       testNode("trojan"),
	}, clientConfig{
		email:        "alice",
		authPassword: "trojan-pass",
	})
	parsed := mustParseURL(t, link)
	if parsed.Scheme != "trojan" || parsed.User.Username() != "trojan-pass" {
		t.Fatalf("unexpected trojan authority %q", link)
	}
	query := parsed.Query()
	assertQuery(t, query, "type", "tcp")
	assertQuery(t, query, "security", "none")
	if got := parsed.Fragment; got != "临时-alice" {
		t.Fatalf("unexpected fragment %q", got)
	}
}

func TestBuildShadowsocksImportURLMatchesXUIShape(t *testing.T) {
	link := buildShadowsocksImportURL(inboundRecord{
		importHost:        "hkvm.kynbbz.top",
		shadowsocksMethod: "aes-128-gcm",
		view:              testNode("shadowsocks"),
	}, clientConfig{
		email:        "alice",
		authPassword: "ss-pass",
	})
	parsed := mustParseURL(t, link)
	if parsed.Scheme != "ss" {
		t.Fatalf("unexpected shadowsocks scheme %q", link)
	}
	encoded := parsed.User.Username()
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode shadowsocks userinfo: %v", err)
	}
	if got := string(decoded); got != "aes-128-gcm:ss-pass" {
		t.Fatalf("unexpected shadowsocks auth %q", got)
	}
	assertQuery(t, parsed.Query(), "type", "tcp")
	if got := parsed.Fragment; got != "临时-alice" {
		t.Fatalf("unexpected fragment %q", got)
	}
}

func TestBuildXUIOverviewHysteriaShareLinks(t *testing.T) {
	const stream = `{"network":"hysteria","security":"tls","tlsSettings":{"alpn":["h3"],"serverName":"tls.example.com"}`
	const salamander = `,"finalmask":{"udp":[{"type":"header-custom"},{"type":"salamander","settings":{"password":"mask+pass&word"}}]}`
	for _, tt := range []struct {
		name       string
		protocol   string
		version    string
		mask       string
		wantScheme string
		wantObfs   string
	}{
		{"3x-ui v2 with salamander", "hysteria", `,"version":2`, salamander, "hysteria2", "salamander"},
		{"3x-ui v2 without salamander", "hysteria", `,"version":2`, "", "hysteria2", ""},
		{"version omitted", "hysteria", "", "", "hysteria2", ""},
		{"explicit hysteria2 protocol", "hysteria2", "", "", "hysteria2", ""},
		{"legacy v1", "hysteria", `,"version":1`, "", "hysteria", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			snapshot := model.AgentSnapshot{XUI: &model.XUISnapshot{Inbounds: []map[string]any{{
				"id":             7,
				"protocol":       tt.protocol,
				"port":           54432,
				"remark":         "test-hy",
				"settings":       `{"clients":[{"email":"alice","auth":"hy-auth","enable":true}]` + tt.version + "}",
				"streamSettings": stream + tt.mask + "}",
			}}}}
			options := XUIOverviewOptions{Entry: model.AgentEntryConfig{ImportDomain: "entry.example.com"}}
			overview := BuildXUIOverviewWithOptions(snapshot, options)
			if len(overview.Clients) != 1 {
				t.Fatalf("got %d clients, want 1", len(overview.Clients))
			}
			link := overview.Clients[0].ImportURL
			parsed := mustParseURL(t, link)
			if parsed.Scheme != tt.wantScheme || parsed.User.Username() != "hy-auth" || parsed.Host != "entry.example.com:54432" {
				t.Fatalf("unexpected hysteria authority %q, want %s scheme", link, tt.wantScheme)
			}
			query := parsed.Query()
			assertQuery(t, query, "security", "tls")
			assertQuery(t, query, "alpn", "h3")
			assertQuery(t, query, "sni", "tls.example.com")
			if tt.wantObfs != "" {
				assertQuery(t, query, "obfs", tt.wantObfs)
				assertQuery(t, query, "obfs-password", "mask+pass&word")
			} else if query.Has("obfs") || query.Has("obfs-password") {
				t.Fatalf("unexpected obfuscation parameters in %q", link)
			}
			if parsed.Fragment != "test-hy-alice" {
				t.Fatalf("unexpected fragment %q", parsed.Fragment)
			}
		})
	}
}

func TestBuildVLESSImportURLIncludesRealitySettings(t *testing.T) {
	link := buildVLESSImportURL(inboundRecord{
		importHost:        "attwin1g1.kynbbz.top",
		vlessEncryption:   "none",
		hysteriaVersion:   0,
		shadowsocksMethod: "",
		view: model.XUINodeView{
			Remark:             "US",
			Port:               20001,
			Protocol:           "vless",
			Network:            "tcp",
			Security:           "reality",
			TLSServerName:      "www.microsoft.com",
			RealityPubKey:      "reality-public-key",
			RealityShortID:     "abcd1234",
			RealityFingerprint: "chrome",
			RealitySpiderX:     "/",
		},
	}, clientConfig{
		email:    "Cepheus",
		authUUID: "ef7cac03-682f-4818-8771-7197b8229522",
		flow:     "xtls-rprx-vision",
	})
	parsed := mustParseURL(t, link)
	query := parsed.Query()
	assertQuery(t, query, "security", "reality")
	assertQuery(t, query, "sni", "www.microsoft.com")
	assertQuery(t, query, "pbk", "reality-public-key")
	assertQuery(t, query, "sid", "abcd1234")
	assertQuery(t, query, "fp", "chrome")
	assertQuery(t, query, "spx", "/")
	assertQuery(t, query, "flow", "xtls-rprx-vision")
}

func TestParseInboundStreamSettingsKeepsTransportOptions(t *testing.T) {
	meta := parseInboundStreamSettings(map[string]any{
		"network":  "grpc",
		"security": "tls",
		"tlsSettings": map[string]any{
			"serverName":  "edge.example.com",
			"fingerprint": "chrome",
			"alpn":        []any{"h2", "http/1.1"},
		},
		"grpcSettings": map[string]any{
			"serviceName": "relay-service",
			"authority":   "grpc.example.com",
		},
	})
	if meta.grpcService != "relay-service" || meta.wsHost != "grpc.example.com" {
		t.Fatalf("unexpected grpc metadata: %#v", meta)
	}
	if meta.alpn != "h2,http/1.1" || meta.tlsFingerprint != "chrome" {
		t.Fatalf("unexpected tls metadata: %#v", meta)
	}

	meta = parseInboundStreamSettings(map[string]any{
		"network":  "ws",
		"security": "reality",
		"wsSettings": map[string]any{
			"path": "/ws",
			"headers": map[string]any{
				"host": "ws.example.com",
			},
		},
		"realitySettings": map[string]any{
			"serverNames": []any{"www.example.com"},
			"settings": map[string]any{
				"publicKey": "public-key",
				"shortId":   "short-id",
				"spiderX":   "/",
			},
		},
	})
	if meta.wsPath != "/ws" || meta.wsHost != "ws.example.com" {
		t.Fatalf("unexpected ws metadata: %#v", meta)
	}
	if meta.realityServer != "www.example.com" || meta.realityPubKey != "public-key" || meta.realityShortID != "short-id" || meta.realitySpider != "/" {
		t.Fatalf("unexpected reality metadata: %#v", meta)
	}
}

func testNode(protocol string) model.XUINodeView {
	return model.XUINodeView{
		Remark:   "临时",
		Port:     47770,
		Protocol: protocol,
		Network:  "tcp",
		Security: "none",
	}
}

func mustParseURL(t *testing.T, link string) *url.URL {
	t.Helper()
	if link == "" {
		t.Fatalf("expected non-empty link")
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse link: %v", err)
	}
	if strings.TrimSpace(parsed.Host) == "" {
		t.Fatalf("expected host in %q", link)
	}
	return parsed
}

func assertQuery(t *testing.T, query url.Values, key string, want string) {
	t.Helper()
	if got := query.Get(key); got != want {
		t.Fatalf("unexpected query %s=%q, want %q", key, got, want)
	}
}
