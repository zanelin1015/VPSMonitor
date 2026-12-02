package server

import (
	"slices"
	"strings"

	"bridge-core/internal/model"
)

const unnamedCustomerIX = "未设置展示名称"

func customerIEPLExitName(exit customerExitDetails, landing model.DashboardAgentView, exitRegion string) string {
	if exit.landingAgentID == "" {
		return firstNonEmptyString(exit.name, exitRegion, "出口")
	}
	name := firstNonEmptyString(landing.CustomerDisplayName, landing.AgentName, exit.name, exit.landingAgentID)
	name = strings.TrimSuffix(name, "落地")
	name = strings.TrimSuffix(name, "出口")
	name = firstNonEmptyString(name, exit.landingAgentID)
	_, landingCode, landingCountry := customerGeoParts("", landing.Geo)
	_, targetCode, targetCountry := customerGeoParts("", exit.landingTargetGeo)
	country := firstNonEmptyString(exit.classifiedCountry, landingCode, targetCode, landingCountry, targetCountry)
	if country == "" || strings.HasPrefix(strings.ToUpper(name), strings.ToUpper(country)+"-") {
		return name
	}
	return country + "-" + name
}

func customerIEPLName(entry, exit string) string {
	return "IEPL-" + entry + "-" + exit
}

func customerIEPLEntryName(entry string, paths []model.CustomerEntranceIXPath) string {
	parts := []string{entry}
	for _, path := range paths {
		if path.Role != "forward" && path.Role != "primary" {
			continue
		}
		for _, name := range path.Names {
			if name != "" && name != unnamedCustomerIX {
				parts = append(parts, name)
			}
		}
	}
	return strings.Join(parts, "-")
}

func groupedCustomerIEPLName(entrances []model.CustomerLinkEntrance) string {
	if len(entrances) == 0 || entrances[0].IEPLExit == "" {
		return ""
	}
	exit := entrances[0].IEPLExit
	names := make([]string, 0, len(entrances))
	for _, entrance := range entrances {
		if entrance.IEPLEntry == "" || entrance.IEPLExit != exit {
			return ""
		}
		entry := customerIEPLEntryName(entrance.IEPLEntry, entrance.IXPaths)
		if !slices.Contains(names, entry) {
			names = append(names, entry)
		}
	}
	return customerIEPLName(strings.Join(names, "/"), exit)
}
