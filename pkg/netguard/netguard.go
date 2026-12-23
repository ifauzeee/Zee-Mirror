// Package netguard keeps URLs chosen by users away from this server and its private network.
package netguard

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var ErrPrivateAddress = errors.New("address is on a private network")

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
}

// blocked decides which addresses are refused. It is atomic because connections that are opened in the
// background may still read it while a test puts it back.
var blocked atomic.Pointer[func(netip.Addr) bool]

func init() { SetBlocked(isPrivate) }

// SetBlocked lets tests reach a local server. The returned function restores the previous rule.
func SetBlocked(f func(netip.Addr) bool) (restore func()) {
	old := blocked.Swap(&f)
	return func() { blocked.Store(old) }
}

func isPrivate(ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, p := range reserved {
		if p.Contains(ip) {
			return true
		}
	}
	return !ip.IsGlobalUnicast() || ip.IsPrivate()
}

// The check runs on the resolved address of every connection, so redirects and DNS tricks are covered.
var dialer = &net.Dialer{
	Timeout: 30 * time.Second,
	Control: func(_, address string, _ syscall.RawConn) error {
		addr, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		if (*blocked.Load())(addr.Addr()) {
			return ErrPrivateAddress
		}
		return nil
	},
}

// DisableCompression: the proxy must pass bodies on unchanged.
var transport = &http.Transport{
	DialContext:         dialer.DialContext,
	TLSHandshakeTimeout: 10 * time.Second,
	IdleConnTimeout:     90 * time.Second,
	DisableCompression:  true,
}

// Client returns an HTTP client that refuses private addresses.
func Client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: transport}
}

// ProxyURL starts a local proxy on first use and returns its address. Programs that open user URLs
// themselves, such as aria2 and yt-dlp, go through it.
var ProxyURL = sync.OnceValue(func() string {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		slog.Error("Failed to start the download proxy, downloads will fail", "error", err)
		return "http://127.0.0.1:9"
	}
	srv := &http.Server{Handler: http.HandlerFunc(serveProxy), ReadHeaderTimeout: 30 * time.Second}
	go func() { slog.Error("Download proxy stopped", "error", srv.Serve(ln)) }()
	return "http://" + ln.Addr().String()
})

var forward = &httputil.ReverseProxy{
	Rewrite:   func(*httputil.ProxyRequest) {},
	Transport: transport,
	ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
		refuse(w, err)
	},
}

func refuse(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	if errors.Is(err, ErrPrivateAddress) {
		status = http.StatusForbidden
	}
	http.Error(w, err.Error(), status)
}

func serveProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		forward.ServeHTTP(w, r)
		return
	}

	remote, err := dialer.DialContext(r.Context(), "tcp", r.Host)
	if err != nil {
		refuse(w, err)
		return
	}
	defer func() { _ = remote.Close() }()

	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		refuse(w, err)
		return
	}
	defer func() { _ = client.Close() }()

	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	go func() {
		_, _ = io.Copy(remote, buffered)
		_ = remote.Close()
	}()
	_, _ = io.Copy(client, remote)
}
