package handlers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

type SystemHandler struct {
	StartTime   time.Time
	Version     string
	AuditLogger *AuditLogger
}

type SystemStatusResponse struct {
	Status     string  `json:"status"`
	Version    string  `json:"version"`
	UptimeSec  float64 `json:"uptime_sec"`
	ServerTime string  `json:"server_time"`
	GoVersion  string  `json:"go_version"`
	OS         string  `json:"os"`
	Arch       string  `json:"arch"`
}

type CommandStatusResponse struct {
	OK     bool   `json:"ok"`
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

// IPsecTunnel represents a single logical tunnel with both static
// configuration (gateways, subnets, IKE version) and dynamic runtime
// status parsed from `ipsec status`.
type IPsecTunnel struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Service       string   `json:"service"`
	LocalGateway  string   `json:"local_gateway"`
	RemoteGateway string   `json:"remote_gateway"`
	LocalSubnets  []string `json:"local_subnets"`
	RemoteSubnets []string `json:"remote_subnets"`
	LocalID       string   `json:"local_id"`
	RemoteID      string   `json:"remote_id"`
	IkeVersion    string   `json:"ike_version"`
	Phase1Status  string   `json:"phase1_status"`
	Phase2Status  string   `json:"phase2_status"`
	Encryption    string   `json:"encryption"`
	BytesIn       string   `json:"bytes_in"`
	BytesOut      string   `json:"bytes_out"`
	LastEstablish string   `json:"last_established"`
	Uptime        string   `json:"uptime"`
	Health        string   `json:"health"`
	PskPresent    bool     `json:"psk_present"`
	PSK           string   `json:"psk,omitempty"`
}

// IPsecTunnelGroup groups tunnels by business service (e.g. Masco UAT).
type IPsecTunnelGroup struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Tunnels []IPsecTunnel `json:"tunnels"`
}

// IPsecTunnelUpdateRequest represents a configuration update for a
// specific IPsec connection in ipsec.conf and (optionally) its PSK in
// ipsec.secrets.
type IPsecTunnelUpdateRequest struct {
	Name          string   `json:"name"`
	LocalGateway  string   `json:"local_gateway"`
	RemoteGateway string   `json:"remote_gateway"`
	LocalSubnets  []string `json:"local_subnets"`
	RemoteSubnets []string `json:"remote_subnets"`
	LocalID       string   `json:"local_id"`
	RemoteID      string   `json:"remote_id"`
	PSK           string   `json:"psk"`
}

// Status returns basic information about the running backend instance.
func (h *SystemHandler) Status(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	uptime := now.Sub(h.StartTime).Seconds()

	resp := SystemStatusResponse{
		Status:     "ok",
		Version:    h.Version,
		UptimeSec:  uptime,
		ServerTime: now.Format(time.RFC3339),
		GoVersion:  runtime.Version(),
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// ServiceStatus returns the output of the backend service status command.
// By default, it calls `systemctl status crdb-backend-test.service` on systems
// where systemd is available. On other systems, it will return an error
// indicating that the command failed.
func (h *SystemHandler) ServiceStatus(w http.ResponseWriter, r *http.Request) {
	out, err := runCommand("systemctl", "status", "crdb-backend-test.service")
	resp := CommandStatusResponse{Output: out}
	if err != nil {
		resp.OK = false
		resp.Error = "command failed"
	} else {
		resp.OK = true
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// IPsecStatus returns the raw output of `ipsec status` so the UI can show
// tunnel state. If the command is not available or fails, an error is
// returned alongside any partial output.
func (h *SystemHandler) IPsecStatus(w http.ResponseWriter, r *http.Request) {
	out, err := runCommand("ipsec", "status")
	resp := CommandStatusResponse{Output: out}
	if err != nil {
		resp.OK = false
		resp.Error = "command failed"
	} else {
		resp.OK = true
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// IPsecTunnels returns a structured view of configured IPsec tunnels,
// enriching static configuration with basic up/down health based on
// the current `ipsec status` output. This powers the IPSec Tunnels
// page in the admin UI.
func (h *SystemHandler) IPsecTunnels(w http.ResponseWriter, r *http.Request) {
	out, err := runCommand("ipsec", "status")
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Error string `json:"error"`
		}{Error: "command failed"})
		return
	}

	// Start with static configuration from ipsec.conf and ipsec.secrets so
	// that even configured-but-down tunnels and their PSK presence are
	// visible in the UI.
	confTunnels := parseIPsecConf()
	enrichWithSecrets(confTunnels)
	// Pre-shared keys are write-only: only their presence is reported.
	for _, t := range confTunnels {
		t.PSK = ""
	}

	// Dynamically enrich tunnels from the actual `ipsec status` output
	// instead of relying on any hard-coded Masco/masco configuration.
	tunnels := parseIPsecStatus(out, confTunnels)

	// Group by environment so the UI can present simple UAT/LIVE options.
	var uatTunnels, liveTunnels []IPsecTunnel
	for _, t := range tunnels {
		nameLower := strings.ToLower(t.Name)
		if strings.Contains(nameLower, "uat") || strings.Contains(nameLower, "test") {
			uatTunnels = append(uatTunnels, t)
		} else if strings.Contains(nameLower, "live") || strings.Contains(nameLower, "prod") {
			liveTunnels = append(liveTunnels, t)
		} else {
			// Default anything unknown to LIVE so there are only two groups
			liveTunnels = append(liveTunnels, t)
		}
	}

	groups := []IPsecTunnelGroup{
		{ID: "uat", Name: "UAT Tunnels", Tunnels: uatTunnels},
		{ID: "live", Name: "LIVE Tunnels", Tunnels: liveTunnels},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(groups)
}

// IPsecTunnelLogs returns recent journalctl log lines that mention a
// specific tunnel name. This gives a quick per-tunnel view without
// having to SSH and run journalctl manually.
func (h *SystemHandler) IPsecTunnelLogs(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if !tunnelNameRe.MatchString(name) {
		http.Error(w, "invalid tunnel name", http.StatusBadRequest)
		return
	}

	// Get a recent slice of logs from the system journal and then
	// filter them in-process for lines that mention the tunnel name.
	raw, err := runCommand("journalctl", "--no-pager", "-n", "500")
	resp := CommandStatusResponse{}
	if err != nil {
		resp.OK = false
		resp.Error = "command failed"
		resp.Output = raw
	} else {
		lines := strings.Split(raw, "\n")
		var filtered []string
		for _, line := range lines {
			if strings.Contains(line, name) {
				filtered = append(filtered, line)
			}
		}
		resp.OK = true
		if len(filtered) > 0 {
			resp.Output = strings.Join(filtered, "\n")
		} else {
			resp.Output = "No log lines found for tunnel " + name
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// UpdateIPsecTunnel applies configuration changes for a single IPsec
// connection into /etc/ipsec.conf and, if a non-empty PSK is provided,
// into /etc/ipsec.secrets. It does not restart IPsec automatically;
// callers should trigger a restart when appropriate.
func (h *SystemHandler) UpdateIPsecTunnel(w http.ResponseWriter, r *http.Request) {
	var req IPsecTunnelUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if err := validateIPsecUpdate(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := updateIPsecConfTunnel(req); err != nil {
		log.Printf("[SYSTEM] ipsec.conf update failed for tunnel %s", req.Name)
		http.Error(w, "failed to update ipsec.conf", http.StatusInternalServerError)
		return
	}

	if strings.TrimSpace(req.PSK) != "" {
		if err := updateIPsecSecrets(req); err != nil {
			log.Printf("[SYSTEM] ipsec.secrets update failed for tunnel %s", req.Name)
			http.Error(w, "failed to update ipsec.secrets", http.StatusInternalServerError)
			return
		}
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogActionJSON(actorID(r), "UPDATE_IPSEC_TUNNEL", "system", 0, nil, redactedIPsecRequest(req), ClientIP(r))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CommandStatusResponse{
		OK:     true,
		Output: "Tunnel updated. Restart IPsec to apply changes.",
	})
}

// normalizeConnName removes ephemeral suffixes added by charon, such as
// [148] (IKE SA instance) or {137} (CHILD SA instance), so we collapse
// all observations back onto the base connection name.
func normalizeConnName(name string) string {
	// Trim anything after a '[' or '{' (e.g., masco[148]: or masco{137}:)
	if idx := strings.IndexAny(name, "[{"); idx > 0 {
		name = name[:idx]
	}
	return strings.TrimSpace(name)
}

// parseIPsecStatus makes a best-effort attempt to discover existing
// tunnels from `ipsec status` output. It only reports tunnels that the
// backend can actually see, so there are no fake Masco/masco entries.
func parseIPsecStatus(out string, byName map[string]*IPsecTunnel) []IPsecTunnel {
	lines := strings.Split(out, "\n")
	if byName == nil {
		byName = make(map[string]*IPsecTunnel)
	}

	// var lastConnName string // Removed unused variable

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}

		// Check for ESTABLISHED lines first (Phase 1 status)
		if strings.Contains(line, "ESTABLISHED") && strings.Index(line, "[") > 0 {
			idx := strings.Index(line, "[")
			name := normalizeConnName(strings.TrimSpace(line[:idx]))
			t := byName[name]
			if t == nil {
				t = &IPsecTunnel{ID: name, Name: name}
				byName[name] = t
			}
			t.Phase1Status = "UP"
			t.Health = "green"
			if estIdx := strings.Index(line, "ESTABLISHED"); estIdx >= 0 {
				rest := strings.TrimSpace(line[estIdx+len("ESTABLISHED"):])
				if comma := strings.Index(rest, ","); comma > 0 {
					t.Uptime = strings.TrimSpace(rest[:comma])
					if lastIdx := strings.Index(rest, "ago"); lastIdx > 0 {
						t.LastEstablish = strings.TrimSpace(rest[:lastIdx+3])
					}
				}
			}
			continue
		}

		// Check for INSTALLED lines (Phase 2 status)
		if strings.Contains(line, "INSTALLED") && strings.Index(line, "{") > 0 {
			idx := strings.Index(line, "{")
			name := normalizeConnName(strings.TrimSpace(line[:idx]))
			t := byName[name]
			if t == nil {
				t = &IPsecTunnel{ID: name, Name: name}
				byName[name] = t
			}
			t.Phase2Status = "UP"
			if t.Health == "" {
				t.Health = "green"
			}
			// Extract bytes in/out - format: "52606 bytes_i (112 pkts, 11s ago), 30268 bytes_o"
			if bytesIdx := strings.Index(line, " bytes_i"); bytesIdx > 0 {
				// Find the number before "bytes_i"
				beforeBytes := line[:bytesIdx]
				// Get last token which should be the number
				fields := strings.Fields(beforeBytes)
				if len(fields) > 0 {
					t.BytesIn = fields[len(fields)-1]
				}
			}
			if bytesIdx := strings.Index(line, " bytes_o"); bytesIdx > 0 {
				// Find the number before "bytes_o"
				beforeBytes := line[:bytesIdx]
				// Get last token which should be the number
				fields := strings.Fields(beforeBytes)
				if len(fields) > 0 {
					t.BytesOut = fields[len(fields)-1]
				}
			}
			continue
		}

		// Match connection name lines with subnets (e.g., "connname: local === remote")
		if idx := strings.Index(line, ":"); idx > 0 && strings.Contains(line, "===") {
			name := normalizeConnName(strings.TrimSpace(line[:idx]))
			t := byName[name]
			if t == nil {
				t = &IPsecTunnel{ID: name, Name: name}
				byName[name] = t
			}
			parts := strings.Split(line, "===")
			if len(parts) == 2 {
				left := strings.TrimSpace(strings.TrimPrefix(parts[0], ":"))
				for i := 0; i < len(left)-1; i++ {
					if left[i] == ':' {
						left = left[i+1:]
						break
					}
				}
				left = strings.TrimSpace(left)
				right := strings.TrimSpace(parts[1])

				leftFields := strings.Fields(left)
				rightFields := strings.Fields(right)

				if len(leftFields) > 0 {
					t.LocalSubnets = []string{leftFields[0]}
				}
				if len(rightFields) > 0 {
					t.RemoteSubnets = append([]string{}, rightFields...)
				}
			}
			continue
		}

		// Match connection name lines (e.g. "connname: local: ... remote: ...")
		if idx := strings.Index(line, ":"); idx > 0 {
			name := normalizeConnName(strings.TrimSpace(line[:idx]))

			// Skip summary/header lines that aren't actual connection names
			if strings.Contains(strings.ToLower(name), "security association") ||
				strings.Contains(strings.ToLower(name), "listening") ||
				strings.Contains(strings.ToLower(name), "connection") {
				continue
			}

			t := byName[name]
			if t == nil {
				t = &IPsecTunnel{ID: name, Name: name}
				byName[name] = t
			}

			// Local/remote address lines
			if strings.Contains(line, "local:") {
				if lidx := strings.Index(line, "["); lidx >= 0 {
					ridx := strings.Index(line[lidx:], "]")
					if ridx > 0 {
						t.LocalID = line[lidx+1 : lidx+ridx]
					}
				}
			}
			if strings.Contains(line, "remote:") {
				if lidx := strings.Index(line, "["); lidx >= 0 {
					ridx := strings.Index(line[lidx:], "]")
					if ridx > 0 {
						t.RemoteID = line[lidx+1 : lidx+ridx]
					}
				}
			}
			continue
		}
	}

	// Finalize defaults and flatten map into a slice.
	res := make([]IPsecTunnel, 0, len(byName))
	for _, t := range byName {
		if t.Phase1Status == "" {
			t.Phase1Status = "DOWN"
		}
		if t.Phase2Status == "" {
			t.Phase2Status = "DOWN"
		}
		if t.Health == "" {
			t.Health = "red"
		}
		res = append(res, *t)
	}

	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res
}

// parseIPsecConf performs a lightweight parse of /etc/ipsec.conf to
// discover statically configured connections. This ensures that even
// tunnels which are currently down (and therefore absent from
// `ipsec status`) are still shown in the dashboard.
func parseIPsecConf() map[string]*IPsecTunnel {
	f, err := os.Open("/etc/ipsec.conf")
	if err != nil {
		return make(map[string]*IPsecTunnel)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	byName := make(map[string]*IPsecTunnel)
	alsoMap := make(map[string]string) // Track which conn inherits from which
	var current *IPsecTunnel

	for scanner.Scan() {
		// Remove comments (start with #, ;, or //) and trim whitespace
		line := scanner.Text()
		if idx := strings.IndexAny(line, "#;"); idx >= 0 {
			line = line[:idx]
		}
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "conn ") {
			namePart := strings.TrimSpace(strings.TrimPrefix(line, "conn "))
			nameFields := strings.Fields(namePart)
			if len(nameFields) == 0 {
				current = nil
				continue
			}
			name := nameFields[0]
			if name == "" || name == "%default" {
				current = nil
				continue
			}
			t := &IPsecTunnel{ID: name, Name: name}
			byName[name] = t
			current = t
			continue
		}

		if current == nil {
			continue
		}

		// Accept both key=value and key value (with or without equals)
		var key, val string
		if eq := strings.Index(line, "="); eq >= 0 {
			key = strings.TrimSpace(line[:eq])
			val = strings.TrimSpace(line[eq+1:])
		} else {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			key = fields[0]
			val = strings.TrimSpace(strings.Join(fields[1:], " "))
		}

		// Support subnets separated by comma or space
		switch key {
		case "also":
			// Track inheritance relationship
			alsoMap[current.Name] = val
		case "left":
			current.LocalGateway = val
		case "right":
			current.RemoteGateway = val
		case "leftsubnet":
			var parts []string
			if strings.Contains(val, ",") {
				for _, p := range strings.Split(val, ",") {
					p = strings.TrimSpace(p)
					if p != "" {
						parts = append(parts, p)
					}
				}
			} else {
				for _, p := range strings.Fields(val) {
					p = strings.TrimSpace(p)
					if p != "" {
						parts = append(parts, p)
					}
				}
			}
			current.LocalSubnets = parts
		case "rightsubnet":
			var parts []string
			if strings.Contains(val, ",") {
				for _, p := range strings.Split(val, ",") {
					p = strings.TrimSpace(p)
					if p != "" {
						parts = append(parts, p)
					}
				}
			} else {
				for _, p := range strings.Fields(val) {
					p = strings.TrimSpace(p)
					if p != "" {
						parts = append(parts, p)
					}
				}
			}
			current.RemoteSubnets = parts
		case "leftid":
			current.LocalID = val
		case "rightid":
			current.RemoteID = val
		case "ike":
			current.IkeVersion = val
		case "esp":
			if current.Encryption == "" {
				current.Encryption = val
			} else {
				current.Encryption = current.Encryption + "; " + val
			}
		}
	}

	if err := scanner.Err(); err != nil {
		log.Printf("failed to read IPsec configuration: %v", err)
		return make(map[string]*IPsecTunnel)
	}

	// Apply inheritance from 'also=' directives
	// This allows connections to inherit settings from other connections
	for childName, parentName := range alsoMap {
		child, childOK := byName[childName]
		parent, parentOK := byName[parentName]
		if !childOK || !parentOK {
			continue
		}

		// Inherit values that weren't explicitly set in the child
		if child.LocalGateway == "" {
			child.LocalGateway = parent.LocalGateway
		}
		if child.RemoteGateway == "" {
			child.RemoteGateway = parent.RemoteGateway
		}
		if len(child.LocalSubnets) == 0 {
			child.LocalSubnets = parent.LocalSubnets
		}
		if len(child.RemoteSubnets) == 0 {
			child.RemoteSubnets = parent.RemoteSubnets
		}
		if child.LocalID == "" {
			child.LocalID = parent.LocalID
		}
		if child.RemoteID == "" {
			child.RemoteID = parent.RemoteID
		}
		if child.IkeVersion == "" {
			child.IkeVersion = parent.IkeVersion
		}
		if child.Encryption == "" {
			child.Encryption = parent.Encryption
		}
	}

	return byName
}

// enrichWithSecrets inspects /etc/ipsec.secrets and marks tunnels
// which appear to have a PSK configured, based on their leftid/rightid.
func enrichWithSecrets(tunnels map[string]*IPsecTunnel) {
	if tunnels == nil {
		return
	}

	f, err := os.Open("/etc/ipsec.secrets")
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		line := scanner.Text()
		if idx := strings.IndexAny(line, "#;"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Only consider PSK lines.
		lower := strings.ToLower(line)
		if !strings.Contains(lower, "psk") {
			continue
		}

		// A typical line looks like:
		//  leftid rightid : PSK "secret"
		// Extract ID tokens before the colon and the PSK value between
		// quotes (if present).
		beforeColon := line
		if c := strings.Index(line, ":"); c >= 0 {
			beforeColon = line[:c]
		}
		ids := strings.Fields(beforeColon)
		if len(ids) < 1 {
			continue
		}

		pskValue := ""
		firstQuote := strings.Index(line, "\"")
		lastQuote := strings.LastIndex(line, "\"")
		if firstQuote >= 0 && lastQuote > firstQuote {
			pskValue = line[firstQuote+1 : lastQuote]
		}

		// Try to match this PSK line to a tunnel
		matched := false

		for _, t := range tunnels {
			if matched {
				break
			}

			// Priority 1: Match by exact connection name (most specific)
			for _, id := range ids {
				if t.Name != "" && id == t.Name {
					t.PskPresent = true
					if pskValue != "" {
						t.PSK = pskValue
					}
					matched = true
					break
				}
			}

			if matched {
				break
			}

			// Priority 2: Match by LocalID and RemoteID together
			idSet := make(map[string]bool)
			for _, id := range ids {
				idSet[id] = true
			}

			if t.LocalID != "" && idSet[t.LocalID] {
				// Found LocalID match - look for RemoteID or accept if only LocalID
				if t.RemoteID == "" || idSet[t.RemoteID] {
					t.PskPresent = true
					if pskValue != "" {
						t.PSK = pskValue
					}
					matched = true
					break
				}
			}

			if matched {
				break
			}

			if t.RemoteID != "" && idSet[t.RemoteID] {
				// Found RemoteID match
				t.PskPresent = true
				if pskValue != "" {
					t.PSK = pskValue
				}
				matched = true
				break
			}
		}
	}
	if err := scanner.Err(); err != nil {
		log.Printf("failed to read IPsec secrets: %v", err)
	}
}

// updateIPsecConfTunnel updates basic attributes (gateways, subnets,
// IDs) for a specific connection block in /etc/ipsec.conf. It keeps
// unrelated options and other connections intact.
func updateIPsecConfTunnel(req IPsecTunnelUpdateRequest) error {
	path := "/etc/ipsec.conf"
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	var out []string

	name := strings.TrimSpace(req.Name)
	inTarget := false
	sawLeft, sawRight := false, false
	sawLeftSubnet, sawRightSubnet := false, false
	sawLeftID, sawRightID := false, false
	indent := "    "

	flushMissing := func() {
		if req.LocalGateway != "" && !sawLeft {
			out = append(out, indent+"left = "+req.LocalGateway)
		}
		if req.RemoteGateway != "" && !sawRight {
			out = append(out, indent+"right = "+req.RemoteGateway)
		}
		if len(req.LocalSubnets) > 0 && !sawLeftSubnet {
			out = append(out, indent+"leftsubnet = "+strings.Join(req.LocalSubnets, ", "))
		}
		if len(req.RemoteSubnets) > 0 && !sawRightSubnet {
			out = append(out, indent+"rightsubnet = "+strings.Join(req.RemoteSubnets, ", "))
		}
		if req.LocalID != "" && !sawLeftID {
			out = append(out, indent+"leftid = "+req.LocalID)
		}
		if req.RemoteID != "" && !sawRightID {
			out = append(out, indent+"rightid = "+req.RemoteID)
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "conn ") {
			if inTarget {
				flushMissing()
				inTarget = false
			}

			// Start of a new conn block; determine if it's the one we
			// want to edit.
			fields := strings.Fields(trimmed)
			connName := ""
			if len(fields) >= 2 {
				connName = fields[1]
			}
			if connName == name {
				inTarget = true
				sawLeft, sawRight = false, false
				sawLeftSubnet, sawRightSubnet = false, false
				sawLeftID, sawRightID = false, false
			}

			out = append(out, line)
			continue
		}

		if inTarget && trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, ";") {
			lower := strings.ToLower(trimmed)
			handled := false

			// Handle more specific keys first so that e.g. leftsubnet
			// does not get caught by the generic "left" matcher.
			if strings.HasPrefix(lower, "leftsubnet") {
				if len(req.LocalSubnets) > 0 {
					out = append(out, indent+"leftsubnet = "+strings.Join(req.LocalSubnets, ", "))
					sawLeftSubnet = true
				}
				handled = true
			} else if strings.HasPrefix(lower, "rightsubnet") {
				if len(req.RemoteSubnets) > 0 {
					out = append(out, indent+"rightsubnet = "+strings.Join(req.RemoteSubnets, ", "))
					sawRightSubnet = true
				}
				handled = true
			} else if strings.HasPrefix(lower, "leftid") {
				if req.LocalID != "" {
					out = append(out, indent+"leftid = "+req.LocalID)
					sawLeftID = true
				}
				handled = true
			} else if strings.HasPrefix(lower, "rightid") {
				if req.RemoteID != "" {
					out = append(out, indent+"rightid = "+req.RemoteID)
					sawRightID = true
				}
				handled = true
			} else if strings.HasPrefix(lower, "left") && (strings.HasPrefix(lower, "left ") || strings.HasPrefix(lower, "left=")) {
				if req.LocalGateway != "" {
					out = append(out, indent+"left = "+req.LocalGateway)
					sawLeft = true
				}
				handled = true
			} else if strings.HasPrefix(lower, "right") && (strings.HasPrefix(lower, "right ") || strings.HasPrefix(lower, "right=")) {
				if req.RemoteGateway != "" {
					out = append(out, indent+"right = "+req.RemoteGateway)
					sawRight = true
				}
				handled = true
			}

			if handled {
				continue
			}
		}

		out = append(out, line)
	}

	if inTarget {
		flushMissing()
	}

	return os.WriteFile(path, []byte(strings.Join(out, "\n")), 0600)
}

// updateIPsecSecrets upserts a PSK entry for a given tunnel into
// /etc/ipsec.secrets, removing any prior PSK lines that match the
// tunnel's IDs or name.
func updateIPsecSecrets(req IPsecTunnelUpdateRequest) error {
	path := "/etc/ipsec.secrets"
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	var lines []string
	if err == nil {
		lines = strings.Split(string(data), "\n")
	}

	var out []string
	nameLower := strings.ToLower(strings.TrimSpace(req.Name))
	localLower := strings.ToLower(strings.TrimSpace(req.LocalID))
	remoteLower := strings.ToLower(strings.TrimSpace(req.RemoteID))

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			out = append(out, line)
			continue
		}
		lower := strings.ToLower(trimmed)
		if !strings.Contains(lower, "psk") {
			out = append(out, line)
			continue
		}

		// If this PSK line appears to belong to this tunnel (by ID or
		// by connection name), drop it so we can write a fresh one.
		if (localLower != "" && strings.Contains(lower, localLower)) ||
			(remoteLower != "" && strings.Contains(lower, remoteLower)) ||
			(nameLower != "" && strings.Contains(lower, nameLower)) {
			continue
		}

		out = append(out, line)
	}

	idPart := ""
	if req.LocalID != "" && req.RemoteID != "" {
		idPart = req.LocalID + " " + req.RemoteID
	} else if req.LocalID != "" {
		idPart = req.LocalID
	} else if req.RemoteID != "" {
		idPart = req.RemoteID
	} else {
		idPart = req.Name
	}

	out = append(out, idPart+` : PSK "`+req.PSK+`"`)

	return os.WriteFile(path, []byte(strings.Join(out, "\n")), 0600)
}

// RestartBackend schedules a restart of the backend service using systemd-run.
// This lets the HTTP handler return a response before systemd actually
// restarts crdb-backend-test.service, avoiding Bad Gateway errors in frontends
// such as nginx that proxy this request.
func (h *SystemHandler) RestartBackend(w http.ResponseWriter, r *http.Request) {
	out, err := runCommand(
		"systemd-run",
		"--on-active=5",
		"--unit=crdb-backend-test-restart",
		"systemctl", "restart", "crdb-backend-test.service",
	)

	resp := CommandStatusResponse{
		Output: out,
	}
	if err != nil {
		resp.OK = false
		resp.Error = "command failed"
	} else {
		resp.OK = true
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(actorID(r), "RESTART_BACKEND", "system", 0, "", statusWord(err), ClientIP(r))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// RestartIPsec restarts the IPsec service (ipsec restart) so that
// configuration or secret changes can take effect.
func (h *SystemHandler) RestartIPsec(w http.ResponseWriter, r *http.Request) {
	out, err := runCommand("ipsec", "restart")
	resp := CommandStatusResponse{Output: out}
	if err != nil {
		resp.OK = false
		resp.Error = "command failed"
	} else {
		resp.OK = true
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(actorID(r), "RESTART_IPSEC", "system", 0, "", statusWord(err), ClientIP(r))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// DeployBackend executes a deployment helper script responsible for
// building and deploying the backend service.
func (h *SystemHandler) DeployBackend(w http.ResponseWriter, r *http.Request) {
	// Trigger deployment in the background so this request can
	// complete before systemd restarts the backend service.
	go func() {
		_, _ = runCommandTimeout(deployTimeout, "/usr/local/bin/deploy-backend-crdb")
	}()

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(actorID(r), "DEPLOY_BACKEND", "system", 0, "", "Deployment started", ClientIP(r))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CommandStatusResponse{
		OK:     true,
		Output: "Deployment started",
	})
}

// DeployFrontend executes a deployment helper script responsible for
// building and deploying the frontend artifacts.
func (h *SystemHandler) DeployFrontend(w http.ResponseWriter, r *http.Request) {
	out, err := runCommandTimeout(deployTimeout, "/usr/local/bin/deploy-frontend-crdb")
	resp := CommandStatusResponse{Output: out}
	if err != nil {
		resp.OK = false
		resp.Error = "command failed"
	} else {
		resp.OK = true
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(actorID(r), "DEPLOY_FRONTEND", "system", 0, "", statusWord(err), ClientIP(r))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// Terminal executes a shell command on the backend host and returns its
// combined stdout/stderr. It is the intended administrator feature, so the
// route must be gated by the dedicated system.terminal permission. The
// command (secrets redacted) is recorded together with the acting user and
// IP before it runs; the output itself is never stored.
func (h *SystemHandler) Terminal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" {
		http.Error(w, "command is required", http.StatusBadRequest)
		return
	}
	if len(cmd) > 4096 {
		http.Error(w, "command too long", http.StatusBadRequest)
		return
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(actorID(r), "TERMINAL_COMMAND", "system", 0, "", RedactString(cmd), ClientIP(r))
	}

	out, err := runCommand("bash", "-lc", cmd)
	resp := CommandStatusResponse{Output: out}
	if err != nil {
		resp.OK = false
		resp.Error = err.Error()
	} else {
		resp.OK = true
	}

	if h.AuditLogger != nil {
		_ = h.AuditLogger.LogAction(actorID(r), "TERMINAL_COMMAND_RESULT", "system", 0, "", fmt.Sprintf("%s; output_bytes=%d", statusWord(err), len(out)), ClientIP(r))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func statusWord(err error) string {
	if err != nil {
		return "failed"
	}
	return "succeeded"
}

// runCommand executes a command with a timeout and a cap on captured output,
// returning the combined standard output and standard error.
func runCommand(name string, args ...string) (string, error) {
	return runCommandTimeout(commandTimeout, name, args...)
}
