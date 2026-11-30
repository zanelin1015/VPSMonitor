package server

import (
	"context"

	"bridge-core/internal/networktest"
)

var networkTestHTTP = networktest.NewHTTPClient()

func requestNetworkTestJSON(ctx context.Context, method, endpoint string, input, output any) error {
	return networktest.RequestJSON(ctx, networkTestHTTP, method, endpoint, input, output)
}
