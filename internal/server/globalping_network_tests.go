package server

import (
	"context"

	"bridge-core/internal/model"
	"bridge-core/internal/networktest"
)

var networkTestHTTP = networktest.NewHTTPClient()

func runGlobalpingNetworkTest(ctx context.Context, kind, host string) []model.AgentNetworkTestPath {
	return networktest.RunGlobalping(ctx, networkTestHTTP, kind, host)
}

func requestNetworkTestJSON(ctx context.Context, method, endpoint string, input, output any) error {
	return networktest.RequestJSON(ctx, networkTestHTTP, method, endpoint, input, output)
}
