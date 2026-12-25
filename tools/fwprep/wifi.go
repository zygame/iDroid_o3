// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/blacktop/go-plist"
)

const (
	wifiServiceID  = "dev.idroid.en0"
	scPrefsRelPath = "private/var/preferences/SystemConfiguration/preferences.plist"
)

func wifiCmd(args []string) error {
	fl := flag.NewFlagSet("wifi", flag.ExitOnError)
	root := fl.String("root", "", "the root")
	remove := fl.Bool("remove", false, "remove the dev.idroid.en0 Wi-Fi service")
	fl.Parse(args)
	if *root == "" || fl.NArg() != 0 {
		usage()
	}
	return syncWifiService(*root, !*remove)
}

// syncWifiService registers or removes Setup:/Network/Service/dev.idroid.en0 in iOS's
// SystemConfiguration preferences.plist so wifid recognizes idroid-dns's
// State:/Network/Service/dev.idroid.en0/IPv4 as en0's primary IPv4 service.
// When another service was primary before this sync, its Proxies are copied to
// dev.idroid.en0 so IPMonitor publishes the system proxy for the service idroid-dns
// exposes. On a first boot before iOS creates preferences.plist, this is a no-op.
func syncWifiService(root string, enable bool) error {
	path := filepath.Join(root, scPrefsRelPath)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Said in fwprep-job.log: without preferences.plist there is no
			// dev.idroid.en0 service for configd to elect, and a silent no-op
			// here looks exactly like a registration that worked.
			fmt.Fprintf(os.Stderr, "fwprep: wifi service not registered: no %s yet\n", scPrefsRelPath)
			return nil
		}
		return err
	}
	doc := map[string]any{}
	if _, err := plist.Unmarshal(raw, &doc); err != nil {
		if len(raw) > 0 && allZero(raw) {
			// Zero-filled: an interrupted write (or a bad copy of the Data
			// volume) left it with no content. iOS cannot read it either, and
			// it holds nothing to keep: set it
			// aside so the system writes its defaults again, instead of
			// failing this refresh on every boot.
			if renameErr := os.Rename(path, path+".corrupt"); renameErr != nil {
				return fmt.Errorf("read %s: %w", scPrefsRelPath, err)
			}
			fmt.Fprintf(os.Stderr, "fwprep: %s was zero-filled; kept as %s.corrupt\n",
				scPrefsRelPath, filepath.Base(scPrefsRelPath))
			return nil
		}
		return fmt.Errorf("read %s: %w", scPrefsRelPath, err)
	}
	curSet, _ := doc["CurrentSet"].(string)
	if !strings.HasPrefix(curSet, "/Sets/") {
		fmt.Fprintf(os.Stderr, "fwprep: wifi service not registered: CurrentSet %q\n", curSet)
		return nil
	}
	setID := strings.TrimPrefix(curSet, "/Sets/")
	if setID == "" {
		fmt.Fprintf(os.Stderr, "fwprep: wifi service not registered: empty CurrentSet\n")
		return nil
	}
	sets, _ := doc["Sets"].(map[string]any)
	set, _ := sets[setID].(map[string]any)
	if set == nil {
		fmt.Fprintf(os.Stderr, "fwprep: wifi service not registered: no set %q\n", setID)
		return nil
	}

	changed := false
	// Said with the outcome below: a proxy the guest is told to use is one of
	// the layers a shared log must be able to rule in or out, and until now
	// nothing in the log package mentioned it at all.
	proxyNote := ""
	services, _ := doc["NetworkServices"].(map[string]any)
	if services == nil && enable {
		services = map[string]any{}
		doc["NetworkServices"] = services
		changed = true
	}
	netMap, _ := set["Network"].(map[string]any)
	if netMap == nil && enable {
		netMap = map[string]any{}
		set["Network"] = netMap
		changed = true
	}

	if enable {
		// iOS can add settings to this service between boots. Update the
		// interface identity in place and keep the other settings and names.
		svc, _ := services[wifiServiceID].(map[string]any)
		if svc == nil {
			svc = map[string]any{}
			services[wifiServiceID] = svc
			changed = true
		}
		iface, _ := svc["Interface"].(map[string]any)
		if iface == nil {
			iface = map[string]any{}
			svc["Interface"] = iface
			changed = true
		}
		for key, value := range map[string]string{
			"DeviceName": "en0",
			"Hardware":   "AirPort",
			"Type":       "Ethernet",
		} {
			if iface[key] != value {
				iface[key] = value
				changed = true
			}
		}
		for _, entry := range []map[string]any{svc, iface} {
			if _, exists := entry["UserDefinedName"]; !exists {
				entry["UserDefinedName"] = "Wi-Fi"
				changed = true
			}
		}

		setSvc, _ := netMap["Service"].(map[string]any)
		if setSvc == nil {
			setSvc = map[string]any{}
			netMap["Service"] = setSvc
			changed = true
		}
		wantLink := map[string]any{"__LINK__": "/NetworkServices/" + wifiServiceID}
		if !reflect.DeepEqual(setSvc[wifiServiceID], wantLink) {
			setSvc[wifiServiceID] = wantLink
			changed = true
		}

		global, _ := netMap["Global"].(map[string]any)
		if global == nil {
			global = map[string]any{}
			netMap["Global"] = global
			changed = true
		}
		ipv4, _ := global["IPv4"].(map[string]any)
		if ipv4 == nil {
			ipv4 = map[string]any{}
			global["IPv4"] = ipv4
			changed = true
		}
		curOrder, _ := ipv4["ServiceOrder"].([]any)
		// Settings writes proxy changes to the real Wi-Fi service, not to
		// dev.idroid.en0. Mirror that service whenever it has a Proxies
		// dictionary, including the disabled dictionary Settings leaves after
		// the user clears the proxy.
		proxies, found := primaryServiceProxies(services, curOrder)
		proxyNote = " (" + proxySummary(proxies, found) + ")"
		if found && !reflect.DeepEqual(svc["Proxies"], proxies) {
			svc["Proxies"] = clonePlistValue(proxies)
			changed = true
		}
		newOrder := make([]any, 0, len(curOrder)+1)
		newOrder = append(newOrder, wifiServiceID)
		for _, item := range curOrder {
			if s, ok := item.(string); ok && s == wifiServiceID {
				continue
			}
			newOrder = append(newOrder, item)
		}
		if !reflect.DeepEqual(curOrder, newOrder) {
			ipv4["ServiceOrder"] = newOrder
			changed = true
		}
	} else {
		if services != nil {
			if _, ok := services[wifiServiceID]; ok {
				delete(services, wifiServiceID)
				changed = true
			}
		}
		// The service is global. Previously active sets can still refer to
		// it even if the global entry has already been removed.
		for _, rawSet := range sets {
			set, _ := rawSet.(map[string]any)
			netMap, _ := set["Network"].(map[string]any)
			setSvc, _ := netMap["Service"].(map[string]any)
			if _, ok := setSvc[wifiServiceID]; ok {
				delete(setSvc, wifiServiceID)
				changed = true
			}
			global, _ := netMap["Global"].(map[string]any)
			ipv4, _ := global["IPv4"].(map[string]any)
			curOrder, _ := ipv4["ServiceOrder"].([]any)
			newOrder := make([]any, 0, len(curOrder))
			for _, item := range curOrder {
				if s, ok := item.(string); ok && s == wifiServiceID {
					continue
				}
				newOrder = append(newOrder, item)
			}
			if len(newOrder) != len(curOrder) {
				ipv4["ServiceOrder"] = newOrder
				changed = true
			}
		}
	}

	if !changed {
		if enable {
			fmt.Fprintf(os.Stderr, "fwprep: wifi service %s current%s\n", wifiServiceID, proxyNote)
		}
		return nil
	}
	out, err := plist.Marshal(doc, plist.BinaryFormat)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", scPrefsRelPath, err)
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if err := writeFileAtomicMode(path, out, st.Mode().Perm()); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "fwprep: wifi service %s %s%s\n", wifiServiceID,
		map[bool]string{true: "registered", false: "removed"}[enable], proxyNote)
	return nil
}

// proxySummary says which proxy kinds the real en0 service has enabled, for
// fwprep-job.log: kinds only, never the proxy's host or port, which are the
// user's. "proxy none" is no Proxies dictionary on that service at all and
// "proxy off" a dictionary with nothing enabled; the guest daemon treats
// both as disabled, but they are different states to tell apart in a log.
func proxySummary(proxies map[string]any, found bool) string {
	if !found {
		return "proxy none"
	}
	var kinds []string
	for _, kind := range []struct{ key, name string }{
		{"HTTPEnable", "http"}, {"HTTPSEnable", "https"}, {"SOCKSEnable", "socks"},
		{"ProxyAutoConfigEnable", "pac"}, {"ProxyAutoDiscoveryEnable", "wpad"},
	} {
		if plistTruthy(proxies[kind.key]) {
			kinds = append(kinds, kind.name)
		}
	}
	if len(kinds) == 0 {
		return "proxy off"
	}
	return "proxy " + strings.Join(kinds, "+")
}

// plistTruthy mirrors the guest daemon's reading of an enable flag: a boolean
// or a nonzero number.
func plistTruthy(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case int64:
		return v != 0
	case uint64:
		return v != 0
	case float64:
		return v != 0
	}
	return false
}

// primaryServiceProxies returns the Proxies dictionary of the first real en0
// service in ServiceOrder, and whether that service has a Proxies dictionary at
// all. A disabled dictionary (no HTTPEnable) is still mirrored so clearing the
// proxy clears iDroid's service too. Missing services and services on other
// interfaces are skipped.
func primaryServiceProxies(services map[string]any, order []any) (map[string]any, bool) {
	for _, item := range order {
		id, ok := item.(string)
		if !ok || id == wifiServiceID {
			continue
		}
		svc, _ := services[id].(map[string]any)
		if svc == nil {
			continue
		}
		iface, _ := svc["Interface"].(map[string]any)
		if iface == nil || iface["DeviceName"] != "en0" {
			continue
		}
		proxies, ok := svc["Proxies"].(map[string]any)
		return proxies, ok
	}
	return nil, false
}

// clonePlistValue copies the containers in a plist value so services do not
// alias one another's dictionaries or arrays in memory before marshaling.
func clonePlistValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = clonePlistValue(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = clonePlistValue(item)
		}
		return out
	default:
		return value
	}
}
