package panels

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"bridge-core/internal/model"
)

func (c *XUIClient) addClient(ctx context.Context, payload map[string]any) (map[string]any, error) {
	inboundID := intValue(payload["inbound_id"])
	inboundTag := strings.TrimSpace(stringFromMap(payload, "inbound_tag"))
	client, err := payloadObject(payload, "client")
	if err != nil {
		return nil, err
	}
	protocol := strings.TrimSpace(stringFromMap(payload, "protocol"))
	email := strings.TrimSpace(stringFromMap(client, "email"))
	if inboundID <= 0 && inboundTag == "" {
		return nil, fmt.Errorf("inbound_id or inbound_tag is required")
	}
	if email == "" {
		return nil, fmt.Errorf("client.email is required")
	}

	inbounds, err := c.loadInboundsForAction(ctx)
	if err != nil {
		return nil, err
	}
	inbound := findInboundForAction(inbounds, inboundID, inboundTag)
	if inbound == nil {
		return nil, fmt.Errorf("inbound not found for new client %s", email)
	}
	inboundID = intValue(inbound["id"])
	effectiveProtocol := firstNonEmptyString(protocol, stringValue(inbound["protocol"]))
	if isAccountBasedInboundProtocol(effectiveProtocol) {
		return c.addInboundAccount(ctx, inbound, client)
	}
	ensureNewInboundClientAuth(client, effectiveProtocol, collectInboundClientUUIDs(inbounds))
	if result, err := c.addClientViaAPI(ctx, inboundID, client); err == nil {
		return map[string]any{"message": result.Msg, "email": email, "client_id": clientPrimaryID(client), "inbound_id": inboundID, "restarted": false}, nil
	}
	if result, err := c.addClientViaInboundDirectAPI(ctx, inboundID, effectiveProtocol, client); err == nil {
		return map[string]any{"message": result.Msg, "email": email, "client_id": clientPrimaryID(client), "inbound_id": inboundID, "restarted": false}, nil
	}
	if result, err := c.addClientViaInboundSettingsAPI(ctx, inboundID, effectiveProtocol, client); err == nil {
		return map[string]any{"message": result.Msg, "email": email, "client_id": clientPrimaryID(client), "inbound_id": inboundID, "restarted": false}, nil
	}

	settings, settingsText, err := decodeInboundSettings(inbound["settings"])
	if err != nil {
		return nil, err
	}
	clients := objectSlice(settings["clients"])
	for _, existing := range clients {
		if strings.EqualFold(strings.TrimSpace(stringValue(existing["email"])), email) {
			return nil, fmt.Errorf("client already exists in inbound: %s", email)
		}
	}
	clientSettings, _ := json.Marshal(map[string]any{"clients": []map[string]any{client}})
	if result, err := c.postJSON(ctx, "/panel/api/inbounds/addClient", map[string]any{
		"id":       inboundID,
		"settings": string(clientSettings),
	}); err == nil {
		return map[string]any{"message": result.Msg, "email": email, "client_id": clientPrimaryID(client), "inbound_id": inboundID, "restarted": false}, nil
	}

	clients = append(clients, client)
	settings["clients"] = clients
	body, err := json.Marshal(settings)
	if err != nil {
		return nil, fmt.Errorf("marshal inbound settings: %w", err)
	}
	if settingsText {
		inbound["settings"] = string(body)
	} else {
		inbound["settings"] = settings
	}
	result, err := c.postJSON(ctx, fmt.Sprintf("/panel/api/inbounds/update/%d", inboundID), inbound)
	if err != nil {
		return nil, err
	}
	return map[string]any{"message": result.Msg, "email": email, "client_id": clientPrimaryID(client), "inbound_id": inboundID, "restarted": false}, nil
}

func (c *XUIClient) addInboundAccount(ctx context.Context, inbound map[string]any, client map[string]any) (map[string]any, error) {
	settings, settingsText, err := decodeInboundSettings(inbound["settings"])
	if err != nil {
		return nil, err
	}
	username := strings.TrimSpace(firstNonEmptyString(
		stringFromMap(client, "user"),
		stringFromMap(client, "email"),
		stringFromMap(client, "id"),
	))
	password := firstNonEmptyString(stringFromMap(client, "pass"), stringFromMap(client, "password"))
	if username == "" {
		return nil, fmt.Errorf("account username is required")
	}
	if password == "" {
		password = randomHexString(12)
	}
	accounts := objectSlice(settings["accounts"])
	for _, account := range accounts {
		if strings.EqualFold(strings.TrimSpace(stringValue(account["user"])), username) {
			return nil, fmt.Errorf("account already exists in inbound: %s", username)
		}
	}
	accounts = append(accounts, map[string]any{"user": username, "pass": password})
	settings["accounts"] = accounts
	if err := encodeInboundSettings(inbound, settings, settingsText); err != nil {
		return nil, err
	}
	inboundID := intValue(inbound["id"])
	result, err := c.postJSON(ctx, fmt.Sprintf("/panel/api/inbounds/update/%d", inboundID), inbound)
	if err != nil {
		return nil, err
	}
	return map[string]any{"message": result.Msg, "email": username, "client_id": username, "inbound_id": inboundID, "restarted": false}, nil
}

func encodeInboundSettings(inbound map[string]any, settings map[string]any, encoded bool) error {
	body, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal inbound settings: %w", err)
	}
	if encoded {
		inbound["settings"] = string(body)
	} else {
		inbound["settings"] = settings
	}
	return nil
}

func isAccountBasedInboundProtocol(protocol string) bool {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "http", "socks", "socks5":
		return true
	default:
		return false
	}
}

func (c *XUIClient) addClientViaAPI(ctx context.Context, inboundID int, client map[string]any) (xuiEnvelope, error) {
	return c.postJSON(ctx, "/panel/api/clients/add", map[string]any{
		"client":     client,
		"inboundIds": []int{inboundID},
	})
}

func (c *XUIClient) addClientViaInboundDirectAPI(ctx context.Context, inboundID int, protocol string, client map[string]any) (xuiEnvelope, error) {
	return c.postJSON(ctx, "/panel/api/inbounds/addClient", map[string]any{
		"inboundId": inboundID,
		"client":    client,
	})
}

func (c *XUIClient) addClientViaInboundSettingsAPI(ctx context.Context, inboundID int, protocol string, client map[string]any) (xuiEnvelope, error) {
	clientSettings, _ := json.Marshal(map[string]any{"clients": []map[string]any{client}})
	return c.postJSON(ctx, "/panel/api/inbounds/addClient", map[string]any{
		"id":       inboundID,
		"settings": string(clientSettings),
	})
}

func (c *XUIClient) readLocalInbounds(ctx context.Context) ([]map[string]any, error) {
	dbPath, _, err := c.resolveLocalDBPath()
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteReadOnlyDSN(dbPath))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}
	return readLocalInbounds(ctx, db)
}

func (c *XUIClient) loadInboundsForAction(ctx context.Context) ([]map[string]any, error) {
	inbounds, err := c.getJSONList(ctx, "/panel/api/inbounds/list")
	if err == nil {
		return inbounds, nil
	}
	localInbounds, localErr := c.readLocalInbounds(ctx)
	if localErr != nil {
		return nil, err
	}
	return localInbounds, nil
}

func findInboundForAction(inbounds []map[string]any, inboundID int, inboundTag string) map[string]any {
	inboundTag = strings.TrimSpace(inboundTag)
	for _, item := range inbounds {
		if inboundID > 0 && intValue(item["id"]) == inboundID {
			return item
		}
		if inboundTag != "" && stringValue(item["tag"]) == inboundTag {
			return item
		}
	}
	for _, item := range inbounds {
		if inboundID > 0 && intValue(item["port"]) == inboundID {
			if inboundTag == "" || stringValue(item["tag"]) == inboundTag {
				return item
			}
		}
	}
	return nil
}

type clientUpdateAddress struct {
	inboundID  int
	inboundTag string
	email      string
	clientID   string
}

func parseClientUpdateAddress(payload map[string]any) (clientUpdateAddress, error) {
	address := clientUpdateAddress{
		inboundID:  intValue(payload["inbound_id"]),
		inboundTag: strings.TrimSpace(stringFromMap(payload, "inbound_tag")),
		email:      strings.TrimSpace(stringFromMap(payload, "email")),
		clientID:   clientIDForUpdate(payload),
	}
	if address.inboundID <= 0 && address.inboundTag == "" {
		return address, fmt.Errorf("inbound_id or inbound_tag is required")
	}
	if address.email == "" {
		return address, fmt.Errorf("email is required")
	}
	return address, nil
}

func (c *XUIClient) updateClientExpiry(ctx context.Context, payload map[string]any) (map[string]any, error) {
	address, err := parseClientUpdateAddress(payload)
	if err != nil {
		return nil, err
	}
	expiryRaw, hasExpiry := payload["expiry_time"]
	if !hasExpiry {
		return nil, fmt.Errorf("expiry_time is required")
	}
	expiryTime, err := clientUpdateInt64(expiryRaw, "expiry_time")
	if err != nil {
		return nil, err
	}
	if expiryTime < 0 {
		return nil, fmt.Errorf("expiry_time must not be negative")
	}
	target, err := c.loadClientUpdateTarget(ctx, address.inboundID, address.inboundTag, address.email, address.clientID)
	if err != nil {
		return nil, err
	}
	target.client["expiryTime"] = expiryTime
	result, err := c.saveClientUpdate(ctx, target, "expiryTime")
	if err != nil {
		return result, err
	}
	result["expiry_time"] = expiryTime
	return result, nil
}

func (c *XUIClient) updateClientTrafficLimit(ctx context.Context, payload map[string]any) (map[string]any, error) {
	address, err := parseClientUpdateAddress(payload)
	if err != nil {
		return nil, err
	}
	totalBytesRaw, hasTotalBytes := payload["total_bytes"]
	if !hasTotalBytes {
		return nil, fmt.Errorf("total_bytes is required")
	}
	totalBytes, err := clientUpdateInt64(totalBytesRaw, "total_bytes")
	if err != nil {
		return nil, err
	}
	if totalBytes < 0 {
		return nil, fmt.Errorf("total_bytes must not be negative")
	}
	target, err := c.loadClientUpdateTarget(ctx, address.inboundID, address.inboundTag, address.email, address.clientID)
	if err != nil {
		return nil, err
	}
	target.client["totalGB"] = totalBytes
	result, err := c.saveClientUpdate(ctx, target, "totalGB")
	if err != nil {
		return result, err
	}
	result["total_bytes"] = totalBytes
	return result, nil
}

func (c *XUIClient) updateClientTrafficReset(ctx context.Context, payload map[string]any) (map[string]any, error) {
	settings, err := model.ParseXUIClientTrafficResetPayload(payload)
	if err != nil {
		return nil, err
	}
	address, err := parseClientUpdateAddress(payload)
	if err != nil {
		return nil, err
	}
	target, err := c.loadClientUpdateTarget(ctx, address.inboundID, address.inboundTag, address.email, address.clientID)
	if err != nil {
		return nil, err
	}
	_, hasPeriod := target.client["trafficReset"]
	_, hasDay := target.client["trafficResetDay"]
	if !target.clientAPI || !hasPeriod || !hasDay {
		return nil, fmt.Errorf("this x-ui panel does not support per-client traffic reset settings; upgrade the panel")
	}
	target.client["trafficReset"] = settings.Period
	target.client["trafficResetDay"] = settings.Day
	result, err := c.saveClientUpdate(ctx, target, "trafficReset", "trafficResetDay")
	if err != nil {
		return result, err
	}
	result["traffic_reset"] = settings.Period
	result["traffic_reset_day"] = settings.Day
	return result, nil
}

func (c *XUIClient) setClientEnabled(ctx context.Context, payload map[string]any) (map[string]any, error) {
	inboundID := intValue(payload["inbound_id"])
	inboundTag := strings.TrimSpace(stringFromMap(payload, "inbound_tag"))
	email := strings.TrimSpace(stringFromMap(payload, "email"))
	clientID := clientIDForUpdate(payload)
	enabled, hasEnabled := boolPayloadValue(payload, "enabled")
	if value, ok := boolPayloadValue(payload, "enable"); ok {
		enabled = value
		hasEnabled = true
	}
	if inboundID <= 0 && inboundTag == "" {
		return nil, fmt.Errorf("inbound_id or inbound_tag is required")
	}
	if email == "" && clientID == "" {
		return nil, fmt.Errorf("email or client_id is required")
	}
	if !hasEnabled {
		return nil, fmt.Errorf("enabled is required")
	}
	target, err := c.loadClientUpdateTarget(ctx, inboundID, inboundTag, email, clientID)
	if err != nil {
		return nil, err
	}
	target.client["enable"] = enabled
	result, err := c.saveClientUpdate(ctx, target, "enable")
	if err == nil {
		result["client_id"] = clientPrimaryID(target.client)
	}
	return result, err
}

func boolPayloadValue(payload map[string]any, key string) (bool, bool) {
	value, ok := payload[key]
	if !ok {
		return false, false
	}
	switch typed := value.(type) {
	case bool:
		return typed, true
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "1", "true", "yes", "on", "enable", "enabled":
			return true, true
		case "0", "false", "no", "off", "disable", "disabled":
			return false, true
		default:
			return false, false
		}
	case int:
		return typed != 0, true
	case int64:
		return typed != 0, true
	case float64:
		return typed != 0, true
	default:
		return false, false
	}
}

func (c *XUIClient) deleteClient(ctx context.Context, payload map[string]any) (map[string]any, error) {
	inboundID := intValue(payload["inbound_id"])
	inboundTag := strings.TrimSpace(stringFromMap(payload, "inbound_tag"))
	email := strings.TrimSpace(stringFromMap(payload, "email"))
	clientID := strings.TrimSpace(firstNonEmptyString(
		stringFromMap(payload, "client_id"),
		stringFromMap(payload, "client_uuid"),
		stringFromMap(payload, "auth_uuid"),
	))
	if inboundID <= 0 && inboundTag == "" {
		return nil, fmt.Errorf("inbound_id or inbound_tag is required")
	}
	if email == "" && clientID == "" {
		return nil, fmt.Errorf("email or client_id is required")
	}
	if isAccountBasedInboundProtocol(stringFromMap(payload, "protocol")) {
		return c.deleteInboundAccount(ctx, inboundID, inboundTag, email, clientID)
	}
	if email != "" {
		routingRefsUpdated, err := c.removeRoutingUserReferences(ctx, email)
		if err != nil {
			return nil, err
		}
		if result, err := c.postJSON(ctx, "/panel/api/clients/del/"+url.PathEscape(email), map[string]any{}); err == nil {
			return map[string]any{"message": result.Msg, "email": email, "client_id": clientID, "inbound_id": inboundID, "routing_refs": routingRefsUpdated}, nil
		}
	}

	inbounds, err := c.getJSONList(ctx, "/panel/api/inbounds/list")
	if err != nil {
		return nil, err
	}
	var inbound map[string]any
	for _, item := range inbounds {
		if inboundID > 0 && intValue(item["id"]) == inboundID {
			inbound = item
			break
		}
		if inboundTag != "" && stringValue(item["tag"]) == inboundTag {
			inbound = item
			break
		}
	}
	if inbound == nil {
		return nil, fmt.Errorf("inbound not found for client %s", firstNonEmptyString(email, clientID))
	}

	settings, settingsText, err := decodeInboundSettings(inbound["settings"])
	if err != nil {
		return nil, err
	}
	clients := objectSlice(settings["clients"])
	removedIndex := -1
	removedClientID := clientID
	for index, client := range clients {
		if clientMatchesDeletePayload(client, email, clientID) {
			removedIndex = index
			if email == "" {
				email = strings.TrimSpace(stringValue(client["email"]))
			}
			if removedClientID == "" {
				removedClientID = firstNonEmptyString(
					stringValue(client["id"]),
					stringValue(client["password"]),
					stringValue(client["email"]),
				)
			}
			break
		}
	}
	if removedIndex < 0 {
		return nil, fmt.Errorf("client not found in inbound: %s", firstNonEmptyString(email, clientID))
	}

	inboundID = intValue(inbound["id"])
	routingRefsUpdated, err := c.removeRoutingUserReferences(ctx, email)
	if err != nil {
		return nil, err
	}
	if removedClientID != "" {
		path := fmt.Sprintf("/panel/api/inbounds/%d/delClient/%s", inboundID, url.PathEscape(removedClientID))
		if result, err := c.postJSON(ctx, path, map[string]any{}); err == nil {
			return map[string]any{"message": result.Msg, "email": email, "client_id": removedClientID, "inbound_id": inboundID, "routing_refs": routingRefsUpdated, "restarted": false}, nil
		}
	}

	clients = append(clients[:removedIndex], clients[removedIndex+1:]...)
	settings["clients"] = clients
	body, err := json.Marshal(settings)
	if err != nil {
		return nil, fmt.Errorf("marshal inbound settings: %w", err)
	}
	if settingsText {
		inbound["settings"] = string(body)
	} else {
		inbound["settings"] = settings
	}
	result, err := c.postJSON(ctx, fmt.Sprintf("/panel/api/inbounds/update/%d", inboundID), inbound)
	if err != nil {
		return nil, err
	}
	return map[string]any{"message": result.Msg, "email": email, "client_id": removedClientID, "inbound_id": inboundID, "routing_refs": routingRefsUpdated, "restarted": false}, nil
}

func (c *XUIClient) deleteInboundAccount(ctx context.Context, inboundID int, inboundTag, username, clientID string) (map[string]any, error) {
	inbounds, err := c.loadInboundsForAction(ctx)
	if err != nil {
		return nil, err
	}
	inbound := findInboundForAction(inbounds, inboundID, inboundTag)
	if inbound == nil {
		return nil, fmt.Errorf("inbound not found for account %s", firstNonEmptyString(username, clientID))
	}
	settings, settingsText, err := decodeInboundSettings(inbound["settings"])
	if err != nil {
		return nil, err
	}
	lookup := firstNonEmptyString(username, clientID)
	accounts := objectSlice(settings["accounts"])
	removedIndex := -1
	for index, account := range accounts {
		if strings.EqualFold(strings.TrimSpace(stringValue(account["user"])), lookup) {
			removedIndex = index
			username = strings.TrimSpace(stringValue(account["user"]))
			break
		}
	}
	if removedIndex < 0 {
		return nil, fmt.Errorf("account not found in inbound: %s", lookup)
	}
	accounts = append(accounts[:removedIndex], accounts[removedIndex+1:]...)
	settings["accounts"] = accounts
	if err := encodeInboundSettings(inbound, settings, settingsText); err != nil {
		return nil, err
	}
	inboundID = intValue(inbound["id"])
	routingRefsUpdated, err := c.removeRoutingUserReferences(ctx, username)
	if err != nil {
		return nil, err
	}
	result, err := c.postJSON(ctx, fmt.Sprintf("/panel/api/inbounds/update/%d", inboundID), inbound)
	if err != nil {
		return nil, err
	}
	return map[string]any{"message": result.Msg, "email": username, "client_id": username, "inbound_id": inboundID, "routing_refs": routingRefsUpdated, "restarted": false}, nil
}

func clientMatchesDeletePayload(client map[string]any, email string, clientID string) bool {
	if email != "" && strings.TrimSpace(stringValue(client["email"])) == email {
		return true
	}
	if clientID == "" {
		return false
	}
	for _, key := range []string{"id", "password", "email"} {
		if strings.TrimSpace(stringValue(client[key])) == clientID {
			return true
		}
	}
	return false
}

func ensureNewInboundClientAuth(client map[string]any, protocol string, usedUUIDs map[string]struct{}) {
	if _, ok := client["enable"]; !ok {
		client["enable"] = true
	}
	if strings.TrimSpace(stringValue(client["subId"])) == "" {
		client["subId"] = randomHexString(8)
	}
	if strings.EqualFold(protocol, "trojan") {
		if strings.TrimSpace(stringValue(client["password"])) == "" {
			client["password"] = randomHexString(16)
		}
		return
	}
	client["id"] = generateUniqueInboundClientUUID(usedUUIDs)
}

func collectInboundClientUUIDs(inbounds []map[string]any) map[string]struct{} {
	used := make(map[string]struct{})
	for _, inbound := range inbounds {
		settings, _, err := decodeInboundSettings(inbound["settings"])
		if err != nil {
			continue
		}
		for _, client := range objectSlice(settings["clients"]) {
			for _, key := range []string{"id", "uuid"} {
				id := strings.ToLower(strings.TrimSpace(stringValue(client[key])))
				if id != "" {
					used[id] = struct{}{}
				}
			}
		}
	}
	return used
}

func generateUniqueInboundClientUUID(used map[string]struct{}) string {
	if used == nil {
		used = make(map[string]struct{})
	}
	for {
		id := randomUUIDString()
		key := strings.ToLower(id)
		if _, exists := used[key]; exists {
			continue
		}
		used[key] = struct{}{}
		return id
	}
}

func clientPrimaryID(client map[string]any) string {
	return firstNonEmptyString(
		stringValue(client["id"]),
		stringValue(client["password"]),
		stringValue(client["email"]),
	)
}

func randomUUIDString() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

func randomHexString(size int) string {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%x", buf)
}
