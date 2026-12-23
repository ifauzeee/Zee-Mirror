package netguard

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
	"time"
)

func TestIsPrivate(t *testing.T) {
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "10.1.2.3": true, "172.18.0.2": true, "192.168.1.1": true, "169.254.169.254": true,
		"100.64.0.1": true, "0.0.0.0": true, "0.1.2.3": true, "::1": true, "fe80::1": true, "fd00::1": true, "::ffff:127.0.0.1": true,
		"8.8.8.8": false, "172.32.0.1": false, "2606:4700::1111": false,
	} {
		if got := isPrivate(netip.MustParseAddr(ip)); got != want {
			t.Errorf("isPrivate(%s) = %v, want %v", ip, got, want)
		}
	}
}

// allowOnly makes 127.0.0.1 count as public; 127.0.0.2 stays private.
func allowOnly(t *testing.T) {
	t.Helper()
	Blocked = func(ip netip.Addr) bool { return ip.String() != "127.0.0.1" }
	t.Cleanup(func() { Blocked = isPrivate })
}

func TestClient_RefusesPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("http://127.0.0.2:1/", http.StatusFound))
	defer srv.Close()

	get := func() error {
		resp, err := Client(5 * time.Second).Get(srv.URL)
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	if err := get(); !errors.Is(err, ErrPrivateAddress) {
		t.Errorf("direct: %v", err)
	}
	allowOnly(t)
	if err := get(); !errors.Is(err, ErrPrivateAddress) {
		t.Errorf("after a redirect: %v", err)
	}
}

func TestProxy(t *testing.T) {
	hello := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") })
	plain, secure := httptest.NewServer(hello), httptest.NewTLSServer(hello)
	defer plain.Close()
	defer secure.Close()

	proxy, err := url.Parse(ProxyURL())
	if err != nil {
		t.Fatal(err)
	}
	tr := secure.Client().Transport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(proxy)
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}

	resp, err := client.Get(plain.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("private http: status %d, want 403", resp.StatusCode)
	}
	if resp, err := client.Get(secure.URL); err == nil {
		_ = resp.Body.Close()
		t.Error("private https: want an error")
	}

	allowOnly(t)
	for _, u := range []string{plain.URL, secure.URL} {
		resp, err := client.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(body) != "hello" {
			t.Errorf("%s: body %q", u, body)
		}
	}
}
