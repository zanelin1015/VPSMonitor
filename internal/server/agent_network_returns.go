package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

const networkTestOutputMarker = "VPSMONITOR_NETWORK_TEST "

func (a *App) runAgentNetworkReturn(ctx context.Context, key networkTestKey, actor model.XUIActionActor, osName string) []model.AgentNetworkTestPath {
	rows := networktest.Rows("return")
	if osName == "" {
		return networktest.RowsError(rows, "Client 尚未上报系统信息")
	}
	ctx, cancel := context.WithTimeout(ctx, 101*time.Second)
	defer cancel()
	for i, carrier := range networktest.Carriers {
		target := a.config.NetworkTestReturnTargets[carrier.Name]
		if target == "" {
			target = carrier.ReturnTarget
			rows[i].City = carrier.Cities[0]
		}
		host := normalizeNetworkTestHost(target)
		if host == "" {
			rows[i].Error = "回程测试目标地址无效"
			continue
		}
		ip, err := networktest.ResolveIP(ctx, host, "ip4")
		if err != nil {
			rows[i].Error = "回程测试目标没有可用的公网 IPv4"
			continue
		}
		rows[i].Target = ip.String()
	}
	shell, command := agentNetworkReturnCommand(rows, key.kind, osName)
	if command == "" {
		return rows
	}
	action, err := a.store.CreateXUIActionWithActor(key.agentID, model.XUIActionRequest{
		Kind:    model.XUIActionExecuteCommand,
		Payload: map[string]any{"command": command, "shell": shell, "timeout_seconds": 84},
	}, actor)
	if err != nil {
		return networktest.RowsError(rows, "下发回程测试失败")
	}
	if a.realtime != nil {
		a.dispatchXUIActionRealtime(key.agentID, action)
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			// Retire pending work so an offline Client does not run it on reconnect.
			_, _ = a.store.CompleteXUIAction(key.agentID, action.ID, model.XUIActionResultRequest{
				Status: model.XUIActionStatusFailed, Error: "回程测试超时",
			})
			return networktest.RowsError(rows, "回程测试超时，请检查 Client 是否在线")
		case <-ticker.C:
		}
		current, found, err := a.store.GetXUIAction(key.agentID, action.ID)
		if err != nil || !found {
			return networktest.RowsError(rows, "读取回程测试结果失败")
		}
		if current.Status == model.XUIActionStatusPending || current.Status == model.XUIActionStatusRunning {
			continue
		}
		output, _ := current.Result["stdout"].(string)
		populateAgentReturnNetworkRows(rows, output, current.Error)
		return rows
	}
}

func agentNetworkReturnCommand(rows []model.AgentNetworkTestPath, kind, osName string) (string, string) {
	var command strings.Builder
	windows := strings.EqualFold(osName, "windows")
	for _, row := range rows {
		addr, err := netip.ParseAddr(row.Target)
		if err != nil || !addr.Is4() || !networkTestPublicIP(addr) {
			continue
		}
		target := addr.String()
		fmt.Fprint(&command, "\n")
		if windows {
			if kind == "route" {
				fmt.Fprintf(&command, "Write-Output '%s%s trace'\ntracert.exe -d -h 22 -w 300 %s\n", networkTestOutputMarker, row.Carrier, target)
			}
			fmt.Fprintf(&command, "Write-Output '%s%s ping-json'\n", networkTestOutputMarker, row.Carrier)
			fmt.Fprintf(&command, "$probe = [Net.NetworkInformation.Ping]::new()\n"+
				"$samples = @(1..5 | ForEach-Object { try { $reply = $probe.Send('%s', 850); if ($reply.Status -eq 'Success') { $reply.RoundtripTime } } catch {} })\n"+
				"$probe.Dispose()\n"+
				"@{total=5;rcv=$samples.Count;avg=($samples | Measure-Object -Average).Average} | ConvertTo-Json -Compress\n", target)
			continue
		}
		if kind == "route" {
			fmt.Fprintf(&command, "if command -v mtr >/dev/null 2>&1 && trace=$(LC_ALL=C mtr -4 -n -r --json -c 3 -m 25 -G 1 %s 2>/dev/null) && [ -n \"$trace\" ]; then\n", target)
			fmt.Fprintf(&command, "  printf '%%s\\n%%s\\n' '%s%s mtr' \"$trace\"\n", networkTestOutputMarker, row.Carrier)
			fmt.Fprintf(&command, "elif command -v traceroute >/dev/null 2>&1; then\n  printf '%%s\\n' '%s%s trace'\n  LC_ALL=C traceroute -n -q 1 -w 1 -m 20 %s 2>/dev/null\n", networkTestOutputMarker, row.Carrier, target)
			fmt.Fprintf(&command, "else\n  printf '%%s\\n' '%s%s missing'\nfi\n", networkTestOutputMarker, row.Carrier)
		}
		pingTimeout := "-W 1"
		if strings.EqualFold(osName, "darwin") || strings.EqualFold(osName, "freebsd") {
			pingTimeout = "-W 1000"
		}
		fmt.Fprintf(&command, "printf '%%s\\n' '%s%s ping'\nLC_ALL=C ping -n -c 5 %s %s 2>/dev/null || true\n", networkTestOutputMarker, row.Carrier, pingTimeout, target)
	}
	if windows {
		return "powershell", command.String()
	}
	return "sh", command.String()
}

func populateAgentReturnNetworkRows(rows []model.AgentNetworkTestPath, output, actionError string) {
	// Each section is delimited independently so completed probes survive a partial timeout.
	sections := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), networkTestOutputMarker)
	for _, section := range sections[1:] {
		header, data, _ := strings.Cut(section, "\n")
		carrier, kind, _ := strings.Cut(header, " ")
		for i := range rows {
			row := &rows[i]
			if row.Carrier != carrier || row.Target == "" {
				continue
			}
			switch kind {
			case "ping":
				row.Stats = parseAgentNetworkPing(data)
			case "ping-json":
				var stats networktest.Stats
				if json.Unmarshal([]byte(data), &stats) == nil {
					row.Stats = stats.Summary()
				}
			case "trace":
				row.Hops = parseAgentNetworkTrace(data)
			case "mtr":
				row.Hops = parseAgentNetworkMTR(data)
			case "missing":
				row.Error = "Client 缺少可用的 mtr 或 traceroute"
			}
		}
	}
	for i := range rows {
		if rows[i].Error != "" || rows[i].Stats != nil || len(rows[i].Hops) > 0 {
			continue
		}
		rows[i].Error = "Client 未返回可用测试结果"
		if actionError != "" {
			rows[i].Error += "（" + actionError + "）"
		}
	}
}

var (
	networkPingPackets = regexp.MustCompile(`(\d+) packets transmitted, (\d+) (?:packets )?received`)
	networkPingRTT     = regexp.MustCompile(`= [0-9.]+/([0-9.]+)/[0-9.]+(?:/[0-9.]+)? ms`)
)

func parseAgentNetworkPing(output string) *model.AgentNetworkStats {
	packets := networkPingPackets.FindStringSubmatch(output)
	if len(packets) != 3 {
		return nil
	}
	sent, _ := strconv.Atoi(packets[1])
	received, _ := strconv.Atoi(packets[2])
	if sent <= 0 || received > sent {
		return nil
	}
	stats := &model.AgentNetworkStats{Loss: 100 * float64(sent-received) / float64(sent)}
	if rtt := networkPingRTT.FindStringSubmatch(output); received > 0 && len(rtt) == 2 {
		if value, err := strconv.ParseFloat(rtt[1], 64); err == nil {
			stats.AverageMS = &value
		}
	}
	return stats
}

func parseAgentNetworkTrace(output string) []model.AgentNetworkTestHop {
	var hops []model.AgentNetworkTestHop
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hop, err := strconv.Atoi(fields[0])
		if err != nil || hop <= 0 || hop > 25 {
			continue
		}
		hops = append(hops, model.AgentNetworkTestHop{})
		for _, field := range fields[1:] {
			if ip, err := netip.ParseAddr(field); err == nil {
				hops[len(hops)-1].IP = ip.String()
				break
			}
		}
	}
	return hops
}

func parseAgentNetworkMTR(output string) []model.AgentNetworkTestHop {
	var report struct {
		Report struct {
			Hubs []struct {
				Host string `json:"host"`
			} `json:"hubs"`
		} `json:"report"`
	}
	if json.Unmarshal([]byte(output), &report) != nil {
		return nil
	}
	hops := make([]model.AgentNetworkTestHop, len(report.Report.Hubs))
	for i, hub := range report.Report.Hubs {
		if ip, err := netip.ParseAddr(hub.Host); err == nil {
			hops[i].IP = ip.String()
		}
	}
	return hops
}
