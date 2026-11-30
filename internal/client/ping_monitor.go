package client

import (
	"context"
	"net/netip"
	"slices"
	"sync"
	"time"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

type pingMonitor struct {
	mu      sync.Mutex
	target  string
	samples []model.AgentPingSample
}

func (m *pingMonitor) setTarget(value string) {
	target := ""
	if ip, err := netip.ParseAddr(value); err == nil && networktest.PublicIP(ip) {
		target = ip.Unmap().String()
	}
	m.mu.Lock()
	m.target = target
	m.mu.Unlock()
}

func (a *App) RunPingMonitor(ctx context.Context) {
	httpClient := networktest.NewHTTPClient()
	timer := time.NewTimer(time.Until(time.Now().Truncate(time.Minute).Add(time.Minute)))
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}

		a.pingMonitor.mu.Lock()
		target := a.pingMonitor.target
		a.pingMonitor.mu.Unlock()
		if target != "" {
			sample := model.AgentPingSample{CollectedAt: time.Now().UTC(), Target: target}
			sample.Results = networktest.RunGlobalping(ctx, httpClient, "ping", target)
			if ctx.Err() != nil {
				return
			}
			a.pingMonitor.add(sample)
		}
		timer.Reset(time.Until(time.Now().Truncate(time.Minute).Add(time.Minute)))
	}
}

func (m *pingMonitor) add(sample model.AgentPingSample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.samples) == model.MaxAgentPingSamples {
		m.samples = slices.Delete(m.samples, 0, 1)
	}
	m.samples = append(m.samples, sample)
}

func (m *pingMonitor) pendingSamples() []model.AgentPingSample {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.samples)
}

func (m *pingMonitor) acknowledge(samples []model.AgentPingSample) {
	if len(samples) == 0 {
		return
	}
	through := samples[len(samples)-1].CollectedAt
	m.mu.Lock()
	defer m.mu.Unlock()
	m.samples = slices.DeleteFunc(m.samples, func(sample model.AgentPingSample) bool {
		return !sample.CollectedAt.After(through)
	})
}
