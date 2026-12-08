package handlers

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const (
	commandTimeout    = 60 * time.Second
	deployTimeout     = 15 * time.Minute
	maxCommandOutput  = 256 * 1024
	maxIPsecFieldSize = 255
)

var (
	tunnelNameRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	ipsecGatewayRe = regexp.MustCompile(`^[A-Za-z0-9_.:%/-]{1,255}$`)
	ipsecSubnetRe  = regexp.MustCompile(`^[A-Za-z0-9:./\[\]_-]{1,128}$`)
)

// cappedBuffer keeps at most maxCommandOutput bytes so a runaway command cannot exhaust memory.
type cappedBuffer struct {
	buf       bytes.Buffer
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	remaining := maxCommandOutput - c.buf.Len()
	if remaining <= 0 {
		c.truncated = true
		return len(p), nil
	}
	if len(p) > remaining {
		c.buf.Write(p[:remaining])
		c.truncated = true
		return len(p), nil
	}
	return c.buf.Write(p)
}

func (c *cappedBuffer) String() string {
	if c.truncated {
		return c.buf.String() + "\n[output truncated]"
	}
	return c.buf.String()
}

// runCommandTimeout runs a command with a deadline and a cap on captured output.
func runCommandTimeout(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var buf cappedBuffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return buf.String(), errors.New("command timed out")
	}
	return buf.String(), err
}

func hasControlOrQuote(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' {
			return true
		}
	}
	return false
}

func validIPsecID(s string) bool {
	if len(s) > maxIPsecFieldSize || hasControlOrQuote(s) || strings.Contains(s, "#") {
		return false
	}
	return true
}

// validateIPsecUpdate guards values that are written verbatim into ipsec.conf and
// ipsec.secrets, preventing injection of extra directives or secret entries.
func validateIPsecUpdate(req *IPsecTunnelUpdateRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	if !tunnelNameRe.MatchString(req.Name) {
		return errors.New("invalid tunnel name")
	}
	req.LocalGateway = strings.TrimSpace(req.LocalGateway)
	req.RemoteGateway = strings.TrimSpace(req.RemoteGateway)
	req.LocalID = strings.TrimSpace(req.LocalID)
	req.RemoteID = strings.TrimSpace(req.RemoteID)

	if req.LocalGateway != "" && !ipsecGatewayRe.MatchString(req.LocalGateway) {
		return errors.New("invalid local gateway")
	}
	if req.RemoteGateway != "" && !ipsecGatewayRe.MatchString(req.RemoteGateway) {
		return errors.New("invalid remote gateway")
	}
	if req.LocalID != "" && !validIPsecID(req.LocalID) {
		return errors.New("invalid local id")
	}
	if req.RemoteID != "" && !validIPsecID(req.RemoteID) {
		return errors.New("invalid remote id")
	}
	for _, list := range [][]string{req.LocalSubnets, req.RemoteSubnets} {
		if len(list) > 32 {
			return errors.New("too many subnets")
		}
		for i, s := range list {
			s = strings.TrimSpace(s)
			list[i] = s
			if !ipsecSubnetRe.MatchString(s) {
				return errors.New("invalid subnet")
			}
		}
	}
	if req.PSK != "" {
		if len(req.PSK) > 256 || hasControlOrQuote(req.PSK) {
			return errors.New("invalid psk")
		}
	}
	return nil
}

// redactedIPsecRequest returns a copy that is safe to store in the audit trail.
func redactedIPsecRequest(req IPsecTunnelUpdateRequest) IPsecTunnelUpdateRequest {
	if req.PSK != "" {
		req.PSK = redactedPlacehold
	}
	return req
}
