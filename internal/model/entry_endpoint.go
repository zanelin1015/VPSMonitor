package model

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Connection describes the existing network. It never changes Docker or NAT.
type EntryConnectionConfig struct {
	Deployment        string `json:"deployment,omitempty"`     // native, docker
	DockerNetwork     string `json:"docker_network,omitempty"` // host, bridge
	PublicAccess      string `json:"public_access,omitempty"`  // none, direct, nat, legacy cnix
	PublicAddress     string `json:"public_address,omitempty"`
	IXEnabled         bool   `json:"ix_enabled,omitempty"`
	IXInternalAddress string `json:"ix_internal_address,omitempty"`
}

const (
	EntryScopePublic = "public"
	EntryScopeIX     = "ix"
	EntryScopeDocker = "docker"
)

func EntryUsesPortMapping(connection EntryConnectionConfig) bool {
	return connection.PublicAccess == "nat" || connection.PublicAccess == "cnix"
}

func (c EntryConnectionConfig) HasIX() bool {
	return c.IXEnabled || c.PublicAccess == "cnix"
}

func (m AgentEntryMapping) ExportScope() string {
	if m.Scope == "" {
		return EntryScopePublic
	}
	return m.Scope
}

type EntryTarget struct {
	Type      string
	ID        string
	Port      int
	Transport string
}

type EntryEndpoint struct {
	Address      string `json:"address,omitempty"`
	Port         int    `json:"port,omitempty"`
	InternalPort int    `json:"internal_port,omitempty"`
	HostPort     int    `json:"host_port,omitempty"`
	Transport    string `json:"transport,omitempty"`
	Mapped       bool   `json:"mapped,omitempty"`
	Error        string `json:"error,omitempty"`
}

func ValidEntryHost(value string) bool {
	value = strings.TrimSpace(value)
	if ip := net.ParseIP(strings.Trim(value, "[]")); ip != nil {
		return !ip.IsUnspecified() && !ip.IsLoopback()
	}
	if strings.Trim(value, "0123456789.") == "" {
		return false
	}
	if value == "" || len(value) > 253 || strings.ContainsAny(value, ":/@?#*[] 	\r\n\\") || strings.EqualFold(strings.TrimSuffix(value, "."), "localhost") {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(value, "."), ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, char := range label {
			if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-') {
				return false
			}
		}
	}
	return true
}

func EntryUsesDockerMapping(entry AgentEntryConfig, targetType string) bool {
	return targetType == "xui" && entry.Connection.Deployment == "docker" && entry.Connection.DockerNetwork == "bridge"
}

func ValidateEntryConnection(entry AgentEntryConfig) error {
	c := entry.Connection
	if c.Deployment != "" && c.Deployment != "native" && c.Deployment != "docker" {
		return fmt.Errorf("x-ui 部署方式无效")
	}
	if c.DockerNetwork != "" && c.DockerNetwork != "host" && c.DockerNetwork != "bridge" {
		return fmt.Errorf("Docker 网络方式无效")
	}
	switch c.PublicAccess {
	case "", "none", "direct", "nat", "cnix":
	default:
		return fmt.Errorf("公网接入方式无效")
	}
	if c.Deployment == "docker" && c.DockerNetwork == "" {
		return fmt.Errorf("请选择 Docker 直通或映射")
	}
	for _, m := range entry.Mappings {
		switch m.ExportScope() {
		case EntryScopePublic, EntryScopeIX, EntryScopeDocker:
		default:
			if m.UseForExport {
				return fmt.Errorf("端口映射类型无效")
			}
		}
	}
	return validateEntryScopes(entry, EntryScopeDocker, EntryScopePublic, EntryScopeIX)
}

func validateEntryScopes(entry AgentEntryConfig, scopes ...string) error {
	for _, scope := range scopes {
		if err := validateEntryScope(entry, scope); err != nil {
			return err
		}
	}
	return nil
}

func validateEntryScope(entry AgentEntryConfig, scope string) error {
	c := entry.Connection
	switch scope {
	case EntryScopePublic:
		if c.PublicAccess == "none" {
			return nil
		}
		if c.PublicAddress != "" && !ValidEntryHost(c.PublicAddress) {
			return fmt.Errorf("公网入口请填写有效域名或 IP，不包含端口或 URL 路径")
		}
	case EntryScopeIX:
		if !c.HasIX() {
			return nil
		}
		if c.IXInternalAddress != "" && !ValidEntryHost(c.IXInternalAddress) {
			return fmt.Errorf("IX 内网入口请填写有效域名或 IP，不包含端口或 URL 路径")
		}
	}
	defaults := map[string]bool{}
	var active []AgentEntryMapping
	for i, m := range entry.Mappings {
		if !m.UseForExport || m.ExportScope() != scope || (scope == EntryScopeDocker && !EntryUsesDockerMapping(entry, "xui")) {
			continue
		}
		if scope == EntryScopePublic && m.Scope == EntryScopePublic && !EntryUsesPortMapping(c) {
			continue
		}
		prefix := fmt.Sprintf("第 %d 条连接映射：", i+1)
		if m.TargetType != "xui" && (scope == EntryScopeDocker || (m.TargetType != "realm" && m.TargetType != "haproxy")) {
			return fmt.Errorf("%s请选择节点类型", prefix)
		}
		if strings.TrimSpace(m.TargetID) == "" {
			return fmt.Errorf("%s请选择节点", prefix)
		}
		if m.TargetType == "xui" {
			if id, err := strconv.Atoi(m.TargetID); err != nil || id <= 0 {
				return fmt.Errorf("%s入站 ID 无效", prefix)
			}
		}
		if !validEntryPort(m.InternalPort) {
			return fmt.Errorf("%s内部端口必须为 1–65535", prefix)
		}
		if m.Transport != "tcp" && m.Transport != "udp" && m.Transport != "both" {
			return fmt.Errorf("%s请选择 TCP、UDP 或 TCP+UDP", prefix)
		}
		hostPort := entryMappingHostPort(entry, m)
		if (scope == EntryScopeDocker || (scope == EntryScopePublic && EntryUsesDockerMapping(entry, m.TargetType))) && !validEntryPort(hostPort) {
			return fmt.Errorf("%s请填写服务器端口（1–65535）", prefix)
		}
		if scope == EntryScopeIX && !validEntryPort(m.ExternalPort) {
			return fmt.Errorf("%s请填写 IX 入口端口（1–65535）", prefix)
		}
		if scope == EntryScopePublic {
			if EntryUsesPortMapping(c) && !validEntryPort(m.ExternalPort) {
				return fmt.Errorf("%s请填写公网端口（1–65535）", prefix)
			}
			if !ValidEntryHost(publicMappingHost(entry, m)) {
				return fmt.Errorf("%s请填写公网入口域名或 IP", prefix)
			}
		}
		key := m.TargetType + ":" + m.TargetID
		if m.DefaultExport && defaults[key] {
			return fmt.Errorf("%s同一节点只能有一个默认导出入口", prefix)
		}
		defaults[key] = defaults[key] || m.DefaultExport
		for _, old := range active {
			if old.TargetType == m.TargetType && old.TargetID == m.TargetID {
				if scope == EntryScopeDocker || scope == EntryScopeIX {
					return fmt.Errorf("%s同一节点只能登记一条此类映射", prefix)
				}
				continue
			}
			if !transportsOverlap(old.Transport, m.Transport) {
				continue
			}
			if scope != EntryScopeIX && EntryUsesDockerMapping(entry, old.TargetType) && EntryUsesDockerMapping(entry, m.TargetType) && entryMappingHostPort(entry, old) == hostPort {
				return fmt.Errorf("%s服务器端口与其他 Docker 节点冲突", prefix)
			}
			if scope == EntryScopeIX && old.ExternalPort == m.ExternalPort {
				return fmt.Errorf("%sIX 入口端口与其他节点冲突", prefix)
			}
			if scope == EntryScopePublic && strings.EqualFold(publicMappingHost(entry, old), publicMappingHost(entry, m)) && publicMappingPort(entry, old) == publicMappingPort(entry, m) {
				return fmt.Errorf("%s公网地址、端口与其他节点冲突", prefix)
			}
		}
		active = append(active, m)
	}
	return nil
}

func publicMappingHost(entry AgentEntryConfig, m AgentEntryMapping) string {
	return firstEntryValue(m.Address, entry.Connection.PublicAddress, entry.ImportDomain)
}

func publicMappingPort(entry AgentEntryConfig, m AgentEntryMapping) int {
	if EntryUsesPortMapping(entry.Connection) {
		return m.ExternalPort
	}
	if EntryUsesDockerMapping(entry, m.TargetType) {
		return entryMappingHostPort(entry, m)
	}
	return m.InternalPort
}

func entryMappingHostPort(entry AgentEntryConfig, m AgentEntryMapping) int {
	if m.ExportScope() == EntryScopePublic && EntryUsesDockerMapping(entry, m.TargetType) {
		for _, candidate := range entry.Mappings {
			if candidate.UseForExport && candidate.ExportScope() == EntryScopeDocker && candidate.TargetType == m.TargetType && candidate.TargetID == m.TargetID {
				return candidate.HostPort
			}
		}
	}
	return m.HostPort
}

func matchingEntryMappings(entry AgentEntryConfig, target EntryTarget, scope string) []AgentEntryMapping {
	var rows []AgentEntryMapping
	for _, m := range entry.Mappings {
		if m.UseForExport && m.ExportScope() == scope && m.TargetType == target.Type && m.TargetID == target.ID {
			rows = append(rows, m)
		}
	}
	return rows
}

func preferredEntryMapping(rows []AgentEntryMapping) (AgentEntryMapping, bool) {
	if len(rows) == 1 {
		return rows[0], true
	}
	for _, row := range rows {
		if row.DefaultExport {
			return row, true
		}
	}
	return AgentEntryMapping{}, false
}

func entryMappingTargetError(mapping AgentEntryMapping, target EntryTarget) string {
	if mapping.InternalPort != target.Port {
		return "节点监听端口已变化，请重新确认映射"
	}
	if mapping.Transport != "both" && mapping.Transport != target.Transport {
		return "映射未覆盖节点所需的 " + strings.ToUpper(target.Transport)
	}
	return ""
}

func ResolveEntryEndpoint(entry AgentEntryConfig, target EntryTarget, fallbackHost string) EntryEndpoint {
	return resolveEntryEndpoint(entry, target, EntryScopePublic, fallbackHost)
}

func ResolveIXEntryEndpoint(entry AgentEntryConfig, target EntryTarget) EntryEndpoint {
	return resolveEntryEndpoint(entry, target, EntryScopeIX, "")
}

func resolveEntryEndpoint(entry AgentEntryConfig, target EntryTarget, scope, fallbackHost string) EntryEndpoint {
	c := entry.Connection
	bridge := EntryUsesDockerMapping(entry, target.Type)
	publicNAT := scope == EntryScopePublic && EntryUsesPortMapping(c)
	out := EntryEndpoint{InternalPort: target.Port, HostPort: target.Port, Transport: target.Transport}
	fail := func(reason string) EntryEndpoint { out.Error = reason; out.Address = ""; out.Port = 0; return out }
	if !validEntryPort(target.Port) {
		return fail("节点监听端口无效")
	}
	if scope == EntryScopePublic && c.PublicAccess == "none" {
		return fail("未启用公网入口")
	}
	if scope == EntryScopeIX && !c.HasIX() {
		return fail("未启用 IX 入口")
	}
	if err := validateEntryScopes(entry, EntryScopeDocker, scope); err != nil {
		return fail(err.Error())
	}

	rows := matchingEntryMappings(entry, target, scope)
	if scope == EntryScopePublic && !publicNAT {
		// Unscoped rows also supported per-node addresses in old direct setups.
		var directRows []AgentEntryMapping
		for _, row := range rows {
			if row.Scope == "" {
				directRows = append(directRows, row)
			}
		}
		rows = directRows
	}
	selected, hasMapping := preferredEntryMapping(rows)
	if !hasMapping && len(rows) > 0 {
		return fail("存在多个映射，请指定默认导出入口")
	}
	if publicNAT && !hasMapping {
		return fail("缺少节点端口映射，请在连接与入口中配置")
	}
	if hasMapping {
		if reason := entryMappingTargetError(selected, target); reason != "" {
			return fail(reason)
		}
	}

	out.Address = firstEntryValue(c.PublicAddress, fallbackHost)
	if scope == EntryScopeIX {
		out.Address = strings.TrimSpace(c.IXInternalAddress)
		if out.Address == "" {
			return fail("请填写 IX 入口地址")
		}
	} else if hasMapping {
		out.Address = publicMappingHost(entry, selected)
	}
	if out.Address == "" {
		return fail("缺少对外连接地址")
	}
	if scope == EntryScopePublic && c.HasIX() && sameEntryAddress(out.Address, c.IXInternalAddress) {
		return fail("IX 地址不能用于公网导出")
	}

	if bridge {
		docker, ok := preferredEntryMapping(matchingEntryMappings(entry, target, EntryScopeDocker))
		if !ok && scope == EntryScopePublic {
			docker, ok = selected, hasMapping
		}
		if !ok {
			// Existing Bridge configurations stored the host port on the public row.
			docker, ok = preferredEntryMapping(matchingEntryMappings(entry, target, EntryScopePublic))
		}
		if !ok || !validEntryPort(docker.HostPort) {
			return fail("缺少节点的 Docker 宿主机端口")
		}
		if reason := entryMappingTargetError(docker, target); reason != "" {
			return fail(reason)
		}
		out.HostPort = docker.HostPort
	}
	out.Address = strings.Trim(out.Address, "[]")
	out.Port = out.HostPort
	if hasMapping && (publicNAT || scope == EntryScopeIX) {
		out.Port = selected.ExternalPort
	}
	out.Mapped = bridge || publicNAT || hasMapping && scope == EntryScopeIX
	return out
}

func sameEntryAddress(a, b string) bool {
	a = strings.Trim(strings.TrimSuffix(strings.TrimSpace(a), "."), "[]")
	b = strings.Trim(strings.TrimSuffix(strings.TrimSpace(b), "."), "[]")
	if ip := net.ParseIP(a); ip != nil {
		return ip.Equal(net.ParseIP(b))
	}
	return strings.EqualFold(a, b)
}

// ResolveMappedEntryEndpoint resolves an individual address for route matching.
func ResolveMappedEntryEndpoint(entry AgentEntryConfig, mapping AgentEntryMapping, target EntryTarget) EntryEndpoint {
	scope := mapping.ExportScope()
	if mapping.Scope == EntryScopePublic && !EntryUsesPortMapping(entry.Connection) {
		return EntryEndpoint{Error: "未启用公网 NAT"}
	}
	single := entry
	single.Mappings = []AgentEntryMapping{mapping}
	for _, other := range entry.Mappings {
		if other.ExportScope() == EntryScopeDocker && scope != EntryScopeDocker ||
			other.ExportScope() == EntryScopePublic && scope == EntryScopeIX {
			single.Mappings = append(single.Mappings, other)
		}
	}
	if scope == EntryScopeIX || (scope == EntryScopeDocker && entry.Connection.HasIX() &&
		(entry.Connection.PublicAccess == "none" || EntryUsesPortMapping(entry.Connection))) {
		return ResolveIXEntryEndpoint(single, target)
	}
	return ResolveEntryEndpoint(single, target, entry.ImportDomain)
}

func XUIEntryTransport(node XUINodeView) string {
	switch strings.ToLower(node.Protocol) {
	case "hysteria", "hysteria2", "tuic", "wireguard":
		return "udp"
	}
	switch strings.ToLower(node.Network) {
	case "kcp", "mkcp", "quic", "udp":
		return "udp"
	}
	if strings.EqualFold(node.Protocol, "shadowsocks") {
		return "both"
	}
	return "tcp"
}

func validEntryPort(port int) bool       { return port > 0 && port <= 65535 }
func transportsOverlap(a, b string) bool { return a == b || a == "both" || b == "both" }
func firstEntryValue(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
