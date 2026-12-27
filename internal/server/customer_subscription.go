package server

import (
	_ "embed"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"bridge-core/internal/model"
)

const (
	mihomoProxyMarker           = "{{VPSMONITOR_PROXIES}}"
	mihomoProxyNameMarker       = "{{VPSMONITOR_PROXY_NAMES}}"
	mihomoFrontProxyGroupMarker = "{{VPSMONITOR_FRONT_PROXY_GROUPS}}"
	mihomoHKProxyNameMarker     = "{{VPSMONITOR_HK_PROXY_NAMES}}"
	mihomoUSProxyNameMarker     = "{{VPSMONITOR_US_PROXY_NAMES}}"
	mihomoSGProxyNameMarker     = "{{VPSMONITOR_SG_PROXY_NAMES}}"
	mihomoTWProxyNameMarker     = "{{VPSMONITOR_TW_PROXY_NAMES}}"
	mihomoNetflixNameMarker     = "{{VPSMONITOR_NETFLIX_PROXY_NAMES}}"
)

//go:embed customer_subscription_acl4ssr.yaml.tmpl
var mihomoSubscriptionTemplate string

func (a *App) handleCustomerSubscription(w http.ResponseWriter, r *http.Request, parts []string) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if len(parts) != 2 || !isMihomoSubscriptionFile(parts[1]) {
		writeError(w, http.StatusNotFound, "subscription not found")
		return
	}
	token, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(token) == "" {
		writeError(w, http.StatusNotFound, "subscription not found")
		return
	}
	user, found, err := a.store.GetCustomerBySubscriptionToken(token)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "subscription not found")
		return
	}
	overview, err := a.customerOverview(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	content := buildMihomoSubscription(user, overview.SubscriptionLinks)
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", customerSubscriptionContentDisposition(user.Username))
	_, _ = w.Write([]byte(content))
}

func customerSubscriptionContentDisposition(username string) string {
	title := strings.TrimSpace(username)
	if title == "" {
		title = "vpsmonitor"
	}
	return fmt.Sprintf(
		"inline; filename=%s; filename*=UTF-8''%s",
		safeSubscriptionFilename(title),
		url.PathEscape(title),
	)
}

func isMihomoSubscriptionFile(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "mihomo.yaml", "mihomo.yml", "clash.yaml", "clash.yml":
		return true
	default:
		return false
	}
}

func buildMihomoSubscription(user model.CustomerUser, links []model.CustomerLinkView) string {
	names := make(map[string]int, len(links))
	frontProxyNames := make(map[int64]string)
	proxies := make([]mihomoProxy, 0, len(links))
	exitProxies := make([]mihomoProxy, 0, len(links))
	frontGroups := make([]mihomoProxyGroup, 0)
	for _, link := range links {
		rawImportURL := strings.TrimSpace(link.ImportURL)
		if !link.Resolved || rawImportURL == "" {
			continue
		}
		name := uniqueSubscriptionName(customerSubscriptionNodeName(link), names)
		proxy, ok := parseMihomoProxy(rawImportURL, name)
		if !ok {
			continue
		}
		proxy.matchName = name
		// Keep transit aliases out of the region and capability matching.
		if len(link.Entrances) == 1 && strings.TrimSpace(link.Remark) == "" {
			entrance := link.Entrances[0]
			if entrance.IEPLEntry != "" && entrance.IEPLExit != "" {
				proxy.matchName = customerIEPLName(entrance.IEPLEntry, entrance.IEPLExit)
			}
		}
		configureMihomoRealityHandshake(&proxy, link.XrayVersion)
		frontNames := make([]string, 0, len(link.FrontProxies))
		for _, frontProxy := range link.FrontProxies {
			if strings.TrimSpace(frontProxy.ShareURL) == "" {
				continue
			}
			frontName, found := frontProxyNames[frontProxy.ID]
			if !found || frontProxy.ID <= 0 {
				frontName = uniqueSubscriptionName(firstNonEmptyString(frontProxy.Name, "前置代理"), names)
				parsed, ok := parseMihomoProxy(frontProxy.ShareURL, frontName)
				if !ok {
					continue
				}
				proxies = append(proxies, parsed)
				if frontProxy.ID > 0 {
					frontProxyNames[frontProxy.ID] = frontName
				}
			}
			frontNames = append(frontNames, frontName)
		}
		if len(frontNames) > 0 {
			groupName := uniqueSubscriptionName(name+" 前置代理", names)
			proxy.DialerProxy = groupName
			frontGroups = append(frontGroups, mihomoProxyGroup{Name: groupName, Proxies: frontNames})
		}
		proxies = append(proxies, proxy)
		exitProxies = append(exitProxies, proxy)
	}
	sort.SliceStable(proxies, func(i, j int) bool {
		return proxies[i].Name < proxies[j].Name
	})
	sort.SliceStable(exitProxies, func(i, j int) bool {
		return exitProxies[i].Name < exitProxies[j].Name
	})

	return renderMihomoSubscription(proxies, exitProxies, frontGroups)
}
