package localcfg

import (
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// DefaultUnresponsiveSeconds is how long a ComfyUI server may leave every request unanswered before the job is given up,
// for an endpoint that leaves unresponsive_seconds out. It is not the stall limit (a server that answers and shows no
// progress): a server that answers nothing at all is of no use however long the job may take.
const DefaultUnresponsiveSeconds = 300

// UnresponsiveLimit is how long requests to a ComfyUI endpoint may all go unanswered; 0 for any other kind.
func (e Endpoint) UnresponsiveLimit() time.Duration {
	if e.Kind != KindComfyUI {
		return 0
	}
	seconds := e.UnresponsiveSeconds
	if seconds <= 0 {
		seconds = DefaultUnresponsiveSeconds
	}
	return time.Duration(seconds) * time.Second
}

// OnThisGPU says whether the server at baseURL runs on this PC, so that its work shares the GPU with the bundled ComfyUI and the
// local LLM: a loopback name or address, the host name of the PC or an address of one of its network interfaces.
func OnThisGPU(baseURL string) bool {
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if name, err := os.Hostname(); err == nil && strings.EqualFold(host, name) {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	if ip = ip.Unmap(); ip.IsLoopback() || ip.IsUnspecified() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	return err == nil && slices.ContainsFunc(addrs, func(a net.Addr) bool {
		n, ok := a.(*net.IPNet)
		if !ok {
			return false
		}
		local, ok := netip.AddrFromSlice(n.IP)
		return ok && local.Unmap() == ip
	})
}

// UnresponsiveError is the end of a job whose ComfyUI answered nothing for After. It is not an "unavailable" answer of the Model
// Adapter: repeating the call would wait just as long. It therefore does not unwrap to the transport error it carries.
type UnresponsiveError struct {
	Endpoint string
	After    time.Duration
	Err      error
}

func (e *UnresponsiveError) Error() string {
	msg := "ComfyUI (" + e.Endpoint + ") did not answer for " + e.After.String()
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}
