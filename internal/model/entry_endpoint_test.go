package model

import (
	"strings"
	"testing"
)

func testMappedEntry() AgentEntryConfig {
	return AgentEntryConfig{Connection: EntryConnectionConfig{Deployment: "docker", DockerNetwork: "bridge", PublicAccess: "nat", PublicAddress: "entry.example.com"}, Mappings: []AgentEntryMapping{{UseForExport: true, TargetType: "xui", TargetID: "7", InternalPort: 20001, HostPort: 30001, ExternalPort: 333, Transport: "tcp"}}}
}

func TestEntryEndpointDeploymentMatrix(t *testing.T) {
	for _, tc := range []struct {
		deployment, network, access string
		port, hostPort              int
	}{
		{"native", "", "direct", 20001, 20001}, {"native", "", "nat", 333, 20001},
		{"native", "", "cnix", 333, 20001},
		{"docker", "host", "direct", 20001, 20001}, {"docker", "host", "nat", 333, 20001},
		{"docker", "host", "cnix", 333, 20001},
		{"docker", "bridge", "direct", 30001, 30001}, {"docker", "bridge", "nat", 333, 30001},
		{"docker", "bridge", "cnix", 333, 30001},
	} {
		t.Run(tc.deployment+tc.network+tc.access, func(t *testing.T) {
			entry := testMappedEntry()
			entry.Connection.Deployment = tc.deployment
			entry.Connection.DockerNetwork = tc.network
			entry.Connection.PublicAccess = tc.access
			out := ResolveEntryEndpoint(entry, EntryTarget{Type: "xui", ID: "7", Port: 20001, Transport: "tcp"}, "egress.example.com")
			if out.Error != "" || out.Address != "entry.example.com" || out.Port != tc.port || out.HostPort != tc.hostPort || out.InternalPort != 20001 {
				t.Fatalf("unexpected endpoint: %+v", out)
			}
		})
	}
}

func TestCNIXConnectionAcceptsIXInternalAddress(t *testing.T) {
	entry := testMappedEntry()
	entry.Connection.PublicAccess = "cnix"
	entry.Connection.IXInternalAddress = "10.0.0.12"
	if err := ValidateEntryConnection(entry); err != nil {
		t.Fatalf("valid CNIX connection rejected: %v", err)
	}
	entry.Connection.IXInternalAddress = "https://10.0.0.12/path"
	if err := ValidateEntryConnection(entry); err == nil || !strings.Contains(err.Error(), "IX 内网入口") {
		t.Fatalf("invalid IX address accepted: %v", err)
	}
}

func TestPublicAndIXEntryEndpoints(t *testing.T) {
	target := EntryTarget{Type: "realm", ID: "hk-ss", Port: 12255, Transport: "both"}
	for _, tc := range []struct {
		access     string
		ixEnabled  bool
		publicPort int
		ixPort     int
	}{
		{"none", false, 0, 0},
		{"direct", false, 12255, 0},
		{"nat", false, 31225, 0},
		{"none", true, 0, 12255},
		{"direct", true, 12255, 12255},
		{"nat", true, 31225, 12255},
		{"cnix", false, 31225, 12255},
	} {
		entry := AgentEntryConfig{
			Connection: EntryConnectionConfig{PublicAccess: tc.access, PublicAddress: "public.example.com", IXEnabled: tc.ixEnabled, IXInternalAddress: "10.0.0.12"},
			Mappings:   []AgentEntryMapping{{UseForExport: true, TargetType: "realm", TargetID: "hk-ss", InternalPort: 12255, ExternalPort: 31225, Transport: "both"}},
		}
		public := ResolveEntryEndpoint(entry, target, "fallback.example.com")
		ix := ResolveIXEntryEndpoint(entry, target)
		if public.Port != tc.publicPort || ix.Port != tc.ixPort ||
			(public.Port != 0 && public.Address != "public.example.com") ||
			(ix.Port != 0 && ix.Address != "10.0.0.12") {
			t.Fatalf("%+v: public=%+v IX=%+v", tc, public, ix)
		}
	}
	entry := AgentEntryConfig{Connection: EntryConnectionConfig{PublicAccess: "nat", IXEnabled: true, IXInternalAddress: "10.0.0.12"},
		Mappings: []AgentEntryMapping{{UseForExport: true, Scope: EntryScopeIX, TargetType: "realm", TargetID: "hk-ss", InternalPort: 12255, ExternalPort: 21225, Transport: "both"}},
	}
	if public := ResolveEntryEndpoint(entry, target, "fallback.example.com"); public.Error == "" {
		t.Fatalf("IX mapping satisfied the public NAT requirement: %+v", public)
	}
	if ix := ResolveIXEntryEndpoint(entry, target); ix.Error != "" || ix.Port != 21225 || ix.Address != "10.0.0.12" {
		t.Fatalf("IX mapping did not resolve independently: %+v", ix)
	}
	entry.Connection.PublicAccess = "direct"
	entry.Mappings = append(entry.Mappings, AgentEntryMapping{UseForExport: true, Scope: EntryScopePublic, TargetType: "realm", TargetID: "hk-ss", InternalPort: 12255, ExternalPort: 31225, Address: "old-nat.example.com", Transport: "both"})
	if public := ResolveEntryEndpoint(entry, target, "direct.example.com"); public.Error != "" || public.Port != 12255 || public.Address != "direct.example.com" {
		t.Fatalf("stored NAT mapping affected direct access: %+v", public)
	}
	entry.Connection.IXInternalAddress = ""
	if ix := ResolveIXEntryEndpoint(entry, target); ix.Error == "" || ix.Address != "" {
		t.Fatalf("missing IX address was accepted: %+v", ix)
	}
}

func TestDockerHostPortIsSharedByPublicAndIX(t *testing.T) {
	entry := testMappedEntry()
	entry.Connection.IXEnabled = true
	entry.Connection.IXInternalAddress = "10.0.0.12"
	target := EntryTarget{Type: "xui", ID: "7", Port: 20001, Transport: "tcp"}
	if ix := ResolveIXEntryEndpoint(entry, target); ix.Error != "" || ix.Port != 30001 {
		t.Fatalf("stored Bridge mapping is unavailable to IX: %+v", ix)
	}
	entry.Mappings[0].HostPort = 0
	entry.Mappings = append(entry.Mappings, AgentEntryMapping{UseForExport: true, Scope: EntryScopeDocker, TargetType: "xui", TargetID: "7", InternalPort: 20001, HostPort: 30002, Transport: "tcp"})
	public := ResolveEntryEndpoint(entry, target, "")
	ix := ResolveIXEntryEndpoint(entry, target)
	if public.Error != "" || public.Port != 333 || public.HostPort != 30002 || ix.Error != "" || ix.Port != 30002 {
		t.Fatalf("wrong Bridge ports: public=%+v IX=%+v", public, ix)
	}
}

func TestEntryEndpointRejectsBrokenMapping(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*AgentEntryConfig)
		want   string
	}{
		{"missing", func(e *AgentEntryConfig) { e.Mappings = nil }, "缺少节点"},
		{"stale", func(e *AgentEntryConfig) { e.Mappings[0].InternalPort = 20002 }, "已变化"},
		{"transport", func(e *AgentEntryConfig) { e.Mappings[0].Transport = "udp" }, "未覆盖"},
		{"port", func(e *AgentEntryConfig) { e.Mappings[0].ExternalPort = 65536 }, "公网端口"},
		{"address", func(e *AgentEntryConfig) { e.Connection.PublicAddress = "https://entry.example.com/path" }, "有效域名"},
		{"host missing", func(e *AgentEntryConfig) { e.Connection.PublicAddress = "" }, "公网入口"},
		{"ambiguous", func(e *AgentEntryConfig) { e.Mappings = append(e.Mappings, e.Mappings[0]) }, "默认导出"},
		{"conflict", func(e *AgentEntryConfig) {
			m := e.Mappings[0]
			m.TargetID = "8"
			m.HostPort = 30002
			e.Mappings = append(e.Mappings, m)
		}, "冲突"},
		{"host conflict", func(e *AgentEntryConfig) {
			m := e.Mappings[0]
			m.TargetID = "8"
			m.ExternalPort = 334
			e.Mappings = append(e.Mappings, m)
		}, "服务器端口"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := testMappedEntry()
			tc.change(&entry)
			result := ResolveEntryEndpoint(entry, EntryTarget{Type: "xui", ID: "7", Port: 20001, Transport: "tcp"}, "wrong-egress.example.com")
			if !strings.Contains(result.Error, tc.want) || result.Port != 0 || result.Address != "" {
				t.Fatalf("unsafe fallback: %+v", result)
			}
		})
	}
}

func TestEntryEndpointLegacyAndDefault(t *testing.T) {
	target := EntryTarget{Type: "xui", ID: "7", Port: 20001, Transport: "tcp"}
	legacy := AgentEntryConfig{Mappings: []AgentEntryMapping{{Address: "old.example.com", ExternalPort: 333, InternalPort: 20001, Protocol: "vless"}}}
	result := ResolveEntryEndpoint(legacy, target, "existing.example.com")
	if result.Error != "" || result.Port != 20001 || result.Address != "existing.example.com" {
		t.Fatalf("legacy behavior changed: %+v", result)
	}
	entry := testMappedEntry()
	second := entry.Mappings[0]
	second.ExternalPort = 444
	second.DefaultExport = true
	entry.Mappings = append(entry.Mappings, second)
	if result = ResolveEntryEndpoint(entry, target, ""); result.Error != "" || result.Port != 444 {
		t.Fatal(result)
	}
	entry.Mappings[0].DefaultExport = true
	if ValidateEntryConnection(entry) == nil {
		t.Fatal("duplicate defaults accepted")
	}
	entry = testMappedEntry()
	second = entry.Mappings[0]
	second.TargetID = "8"
	second.Transport = "udp"
	entry.Mappings = append(entry.Mappings, second)
	if err := ValidateEntryConnection(entry); err != nil {
		t.Fatalf("distinct transports may share a port: %v", err)
	}
}

func TestEntryHosts(t *testing.T) {
	for _, host := range []string{"nat.example.com", "1.161.63.29", "2001:db8::1", "[2001:db8::1]"} {
		if !ValidEntryHost(host) {
			t.Errorf("valid host rejected: %s", host)
		}
	}
	for _, host := range []string{"https://example.com", "example.com:333", "999.1.2.3", "0.0.0.0", "::", "::1", "127.0.0.1", "localhost.", "*.example.com", "a b.com"} {
		if ValidEntryHost(host) {
			t.Errorf("invalid host accepted: %s", host)
		}
	}
}
