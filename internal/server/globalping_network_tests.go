package server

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

const globalpingNetworkAPI = "https://api.globalping.io/v1"

var networkTestHTTP = &http.Client{
	Timeout: 8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type globalpingNetworkLocation struct {
	Country string `json:"country"`
	City    string `json:"city"`
	ASN     int    `json:"asn"`
}

type globalpingNetworkSelection struct {
	globalpingNetworkLocation
	Limit int `json:"limit"`
}

type globalpingNetworkStats struct {
	Total int      `json:"total"`
	Rcv   int      `json:"rcv"`
	Avg   *float64 `json:"avg"`
}

func (s globalpingNetworkStats) summary() *model.AgentNetworkStats {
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
	Address string                 `json:"resolvedAddress"`
	ASN     []int                  `json:"asn"`
	Stats   globalpingNetworkStats `json:"stats"`
}

type globalpingNetworkResult struct {
	Probe  globalpingNetworkLocation `json:"probe"`
	Result struct {
		Status  string                 `json:"status"`
		Address string                 `json:"resolvedAddress"`
		Stats   globalpingNetworkStats `json:"stats"`
		Hops    []globalpingNetworkHop `json:"hops"`
	} `json:"result"`
}

func runGlobalpingNetworkTest(ctx context.Context, kind, host string) []model.AgentNetworkTestPath {
	ctx, cancel := context.WithTimeout(ctx, 52*time.Second)
	defer cancel()
	rows := networkTestRows("forward")
	ip, err := resolveNetworkTestIP(ctx, host, "")
	if err != nil {
		return networkTestRowsError(rows, err.Error())
	}
	target := ip.String()
	for i := range rows {
		rows[i].Target = target
	}
	var probes []struct {
		Location globalpingNetworkLocation `json:"location"`
	}
	if err := requestNetworkTestJSON(ctx, http.MethodGet, globalpingNetworkAPI+"/probes", nil, &probes); err != nil {
		return networkTestRowsError(rows, networkTestProviderError("读取 Globalping 在线探针", err))
	}
	available := make([]globalpingNetworkLocation, 0, len(probes))
	for _, probe := range probes {
		if probe.Location.Country == "CN" {
			available = append(available, probe.Location)
		}
	}
	var selected []globalpingNetworkSelection
	for i, carrier := range networkTestCarriers {
		source := selectNetworkTestProbe(available, carrier)
		if source.ASN == 0 {
			rows[i].Error = "当前没有可用的运营商探针"
			continue
		}
		rows[i].City, rows[i].SourceASN = source.City, source.ASN
		selected = append(selected, globalpingNetworkSelection{source, 1})
	}
	if len(selected) == 0 {
		return rows
	}
	testType, packets := "ping", 5
	if kind == "route" {
		testType, packets = "mtr", 3
	}
	request := map[string]any{
		"type": testType, "target": target, "locations": selected,
		"measurementOptions": map[string]any{"packets": packets},
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := requestNetworkTestJSON(ctx, http.MethodPost, globalpingNetworkAPI+"/measurements", request, &created); err != nil {
		return networkTestRowsError(rows, networkTestProviderError("发起 Globalping 测试", err))
	}
	if created.ID == "" {
		return networkTestRowsError(rows, "Globalping 未返回测量 ID")
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return networkTestRowsError(rows, "Globalping 测试超时")
		case <-ticker.C:
		}
		var measurement struct {
			Status  string                    `json:"status"`
			Results []globalpingNetworkResult `json:"results"`
		}
		if err := requestNetworkTestJSON(ctx, http.MethodGet, globalpingNetworkAPI+"/measurements/"+url.PathEscape(created.ID), nil, &measurement); err != nil {
			return networkTestRowsError(rows, networkTestProviderError("读取 Globalping 结果", err))
		}
		if measurement.Status != "in-progress" {
			populateGlobalpingNetworkRows(rows, measurement.Results)
			return rows
		}
	}
}

func selectNetworkTestProbe(available []globalpingNetworkLocation, carrier networkTestCarrier) globalpingNetworkLocation {
	for _, city := range carrier.cities {
		for _, asn := range carrier.asns {
			for _, probe := range available {
				if probe.ASN == asn && strings.EqualFold(probe.City, city) {
					return probe
				}
			}
		}
	}
	for _, asn := range carrier.asns {
		for _, probe := range available {
			if probe.ASN == asn {
				return probe
			}
		}
	}
	return globalpingNetworkLocation{}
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
		if normalizeNetworkTestHost(result.Address) != row.Target {
			row.Error = "探针返回的目标地址与测试入口不一致"
			continue
		}
		row.Stats = result.Stats.summary()
		for _, hop := range result.Hops {
			info := model.AgentNetworkTestHop{}
			if ip, err := netip.ParseAddr(hop.Address); err == nil {
				info.IP = ip.Unmap().String()
			}
			if len(hop.ASN) == 1 {
				info.ASN = hop.ASN[0]
			}
			row.Hops = append(row.Hops, info)
			if stats := hop.Stats.summary(); info.IP == row.Target && stats != nil {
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

func requestNetworkTestJSON(ctx context.Context, method, endpoint string, input, output any) error {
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
	response, err := networkTestHTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 12<<20)).Decode(output)
}
