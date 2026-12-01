package panels

import (
	"context"
	"fmt"

	"bridge-core/internal/model"
)

func (c *XUIClient) ExecuteAction(ctx context.Context, action model.XUIAction) (map[string]any, error) {
	if err := c.ensureActionSession(ctx); err != nil {
		if !actionCanUseLocalXrayFallback(action.Kind) {
			return nil, err
		}
		c.invalidateSession()
	}
	result, err := c.executeActionAuthenticated(ctx, action)
	// A non-nil result means the action has already saved changes. Never replay
	// a destructive action because the subsequent restart lost authentication.
	if err == nil || result != nil || !isXUIAuthError(err) || c.hasAPIToken() {
		return result, err
	}
	c.invalidateSession()
	if loginErr := c.login(ctx); loginErr != nil {
		return nil, loginErr
	}
	return c.executeActionAuthenticated(ctx, action)
}

func actionCanUseLocalXrayFallback(kind string) bool {
	switch kind {
	case model.XUIActionAddOutbound, model.XUIActionAddRoutingRule, model.XUIActionUpsertRoutingRule, model.XUIActionUpdateRoutingRule, model.XUIActionDeleteRoutingRules, model.XUIActionDeleteOutbounds:
		return true
	default:
		return false
	}
}

func (c *XUIClient) executeActionAuthenticated(ctx context.Context, action model.XUIAction) (map[string]any, error) {
	switch action.Kind {
	case model.XUIActionManualResetClientTraffic:
		return c.manualResetClientTraffic(ctx, action.Payload)
	case model.XUIActionAddClient:
		return c.addClient(ctx, action.Payload)
	case model.XUIActionAddOutbound:
		return c.addOutbound(ctx, action.Payload)
	case model.XUIActionAddRoutingRule:
		return c.addRoutingRule(ctx, action.Payload)
	case model.XUIActionUpsertRoutingRule:
		return c.upsertRoutingRule(ctx, action.Payload)
	case model.XUIActionUpdateRoutingRule:
		return c.updateRoutingRule(ctx, action.Payload)
	case model.XUIActionDeleteRoutingRules:
		return c.deleteRoutingRules(ctx, action.Payload)
	case model.XUIActionDeleteOutbounds:
		return c.deleteOutbounds(ctx, action.Payload)
	case model.XUIActionUpdateClientExpiry:
		return c.updateClientExpiry(ctx, action.Payload)
	case model.XUIActionUpdateClientTraffic:
		return c.updateClientTrafficLimit(ctx, action.Payload)
	case model.XUIActionUpdateClientTrafficReset:
		return c.updateClientTrafficReset(ctx, action.Payload)
	case model.XUIActionUpdateClientConfig:
		return c.updateClientConfig(ctx, action.Payload)
	case model.XUIActionSetClientEnabled:
		return c.setClientEnabled(ctx, action.Payload)
	case model.XUIActionDeleteClient:
		return c.deleteClient(ctx, action.Payload)
	default:
		return nil, fmt.Errorf("unsupported x-ui action kind: %s", action.Kind)
	}
}
