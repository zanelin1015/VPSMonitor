package networktest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"bridge-core/internal/model"
)

const globalpingAPI = "https://api.globalping.io/v1"

func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type Location struct {
	Country string `json:"country"`
	City    string `json:"city"`
	ASN     int    `json:"asn"`
}

type Selection struct {
	Location
	Limit int `json:"limit"`
}

type Stats struct {
	Total int      `json:"total"`
	Rcv   int      `json:"rcv"`
	Avg   *float64 `json:"avg"`
}

func (s Stats) Summary() *model.AgentNetworkStats {
	if s.Total <= 0 || s.Rcv < 0 || s.Rcv > s.Total {
		return nil
	}
	stats := &model.AgentNetworkStats{Loss: 100 * float64(s.Total-s.Rcv) / float64(s.Total)}
	if s.Rcv > 0 {
		stats.AverageMS = s.Avg
	}
	return stats
}

type globalpingNetworkHop struct {
	Address string `json:"resolvedAddress"`
	ASN     []int  `json:"asn"`
	Stats   Stats  `json:"stats"`
}

type globalpingNetworkResult struct {
	Probe  Location `json:"probe"`
	Result struct {
		Status  string                 `json:"status"`
		Address string                 `json:"resolvedAddress"`
		Stats   Stats                  `json:"stats"`
		Hops    []globalpingNetworkHop `json:"hops"`
	} `json:"result"`
}

func RunGlobalping(ctx context.Context, client *http.Client, kind, host string) []model.AgentNetworkTestPath {
	ctx, cancel := context.WithTimeout(ctx, 52*time.Second)
	defer cancel()
	rows := Rows("forward")
	ip, err := ResolveIP(ctx, host, "")
	if err != nil {
		return RowsError(rows, err.Error())
	}
	target := ip.String()
	for i := range rows {
		rows[i].Target = target
	}
	var probes []struct {
		Location Location `json:"location"`
	}
	if err := RequestJSON(ctx, client, http.MethodGet, globalpingAPI+"/probes", nil, &probes); err != nil {
		return RowsError(rows, networkTestProviderError("读取 Globalping 在线探针", err))
	}
	available := make([]Location, 0, len(probes))
	for _, probe := range probes {
		if probe.Location.Country == "CN" {
			available = append(available, probe.Location)
		}
	}
	var selected []Selection
	for i, carrier := range Carriers {
		source := selectNetworkTestProbe(available, carrier)
		if source.ASN == 0 {
			rows[i].Error = "当前没有可用的运营商探针"
			continue
		}
		rows[i].City, rows[i].SourceASN = source.City, source.ASN
		selected = append(selected, Selection{source, 1})
	}
	if len(selected) == 0 {
		return rows
	}
	testType, packets := "ping", 5
	if kind == "route" {
		testType, packets = "mtr", 3
	}
	ipVersion := 4
	if ip.Is6() {
		ipVersion = 6
	}
	request := map[string]any{
		"type": testType, "target": target, "locations": selected,
		"measurementOptions": map[string]any{"packets": packets, "ipVersion": ipVersion},
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := RequestJSON(ctx, client, http.MethodPost, globalpingAPI+"/measurements", request, &created); err != nil {
		return RowsError(rows, networkTestProviderError("发起 Globalping 测试", err))
	}
	if created.ID == "" {
		return RowsError(rows, "Globalping 未返回测量 ID")
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return RowsError(rows, "Globalping 测试超时")
		case <-ticker.C:
		}
		var measurement struct {
			Status  string                    `json:"status"`
			Results []globalpingNetworkResult `json:"results"`
		}
		if err := RequestJSON(ctx, client, http.MethodGet, globalpingAPI+"/measurements/"+url.PathEscape(created.ID), nil, &measurement); err != nil {
			return RowsError(rows, networkTestProviderError("读取 Globalping 结果", err))
		}
		if measurement.Status != "in-progress" {
			populateGlobalpingNetworkRows(rows, measurement.Results)
			return rows
		}
	}
}

func selectNetworkTestProbe(available []Location, carrier Carrier) Location {
	for _, city := range carrier.Cities {
		for _, asn := range carrier.ASNs {
			for _, probe := range available {
				if probe.ASN == asn && strings.EqualFold(probe.City, city) {
					return probe
				}
			}
		}
	}
	for _, asn := range carrier.ASNs {
		for _, probe := range available {
			if probe.ASN == asn {
				return probe
			}
		}
	}
	return Location{}
}

func populateGlobalpingNetworkRows(rows []model.AgentNetworkTestPath, results []globalpingNetworkResult) {
	for i := range rows {
		row := &rows[i]
		if row.Error != "" {
			continue
		}
		match := slices.IndexFunc(results, func(result globalpingNetworkResult) bool {
			return result.Probe.Country == "CN" && result.Probe.ASN == row.SourceASN && result.Probe.City == row.City
		})
		if match < 0 {
			row.Error = "探针未返回此次测试结果"
			continue
		}
		result := results[match].Result
		if result.Status != "finished" {
			row.Error = "探针未完成测试"
			continue
		}
		if NormalizeHost(result.Address) != row.Target {
			row.Error = "探针返回的目标地址与测试入口不一致"
			continue
		}
		row.Stats = result.Stats.Summary()
		for _, hop := range result.Hops {
			info := model.AgentNetworkTestHop{}
			if ip, err := netip.ParseAddr(hop.Address); err == nil {
				info.IP = ip.Unmap().String()
			}
			if len(hop.ASN) == 1 {
				info.ASN = hop.ASN[0]
			}
			row.Hops = append(row.Hops, info)
			if stats := hop.Stats.Summary(); info.IP == row.Target && stats != nil {
				row.Stats = stats
			}
		}
		if row.Stats == nil && len(row.Hops) == 0 {
			row.Error = "探针未返回统计数据或跳点"
		} else if row.Stats == nil {
			row.Error = "目标未响应 MTR，已保留跳点"
		}
	}
}

func networkTestProviderError(operation string, err error) string {
	if strings.Contains(err.Error(), "HTTP 429") {
		return "Globalping 已达到调用额度，请稍后重试"
	}
	return fmt.Sprintf("%s失败（%v）", operation, err)
}

func RequestJSON(ctx context.Context, client *http.Client, method, endpoint string, input, output any) error {
	var body io.Reader
	if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("User-Agent", "VPSMonitor")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 12<<20)).Decode(output)
}
