package v1

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cheetahfox/ceph-prometheus-locator/cephlocator"
	"github.com/cheetahfox/ceph-prometheus-locator/config"
	"github.com/gofiber/fiber/v2"
)

func TestRewriteTargetDomains(t *testing.T) {
	input := []byte(`[{"targets":["atlas.pleaides:9283","192.168.66.69:8765"],"labels":{"job":"ceph"},"extra":{"keep":true}}]`)

	got, err := rewriteTargetDomains(input, "cheetahfox.com")
	if err != nil {
		t.Fatalf("rewriteTargetDomains() error = %v", err)
	}

	var groups []map[string]json.RawMessage
	if err := json.Unmarshal(got, &groups); err != nil {
		t.Fatalf("rewritten response is not valid JSON: %v", err)
	}

	var targets []string
	if err := json.Unmarshal(groups[0]["targets"], &targets); err != nil {
		t.Fatalf("failed to decode rewritten targets: %v", err)
	}
	if len(targets) != 2 || targets[0] != "atlas.cheetahfox.com:9283" || targets[1] != "192.168.66.69:8765" {
		t.Errorf("rewritten targets = %v, want [atlas.cheetahfox.com:9283 192.168.66.69:8765]", targets)
	}
	if _, exists := groups[0]["labels"]; !exists {
		t.Error("rewritten response lost labels")
	}
	if _, exists := groups[0]["extra"]; !exists {
		t.Error("rewritten response lost unknown fields")
	}
}

func TestRewriteTargetDomainsWithoutDomain(t *testing.T) {
	input := []byte(`[{"targets":["atlas.pleaides:9283"]}]`)

	got, err := rewriteTargetDomains(input, "")
	if err != nil {
		t.Fatalf("rewriteTargetDomains() error = %v", err)
	}
	if string(got) != string(input) {
		t.Errorf("rewriteTargetDomains() = %s, want unchanged %s", got, input)
	}
}

func TestRewriteTargetDomainsRejectsInvalidDomain(t *testing.T) {
	_, err := rewriteTargetDomains([]byte(`[{"targets":["atlas.pleaides:9283"]}]`), "bad/domain")
	if err == nil {
		t.Fatal("rewriteTargetDomains() expected an error for an invalid domain")
	}
}

func TestGetLocationProxiesAndRewritesTargets(t *testing.T) {
	upstreamQuery := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamQuery <- r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"targets":["atlas.pleaides:9283"],"labels":{}}]`)
	}))
	defer upstream.Close()

	originalHosts := cephlocator.Hosts
	cephlocator.Hosts = map[string]*cephlocator.Host{
		"test": {HostUrl: upstream.URL + "/sd-config", Active: true},
	}
	defer func() {
		cephlocator.Hosts = originalHosts
	}()

	originalDomain := config.HostDomain
	config.HostDomain = "cheetahfox.com"
	defer func() {
		config.HostDomain = originalDomain
	}()

	app := fiber.New()
	app.Get("/sd-config", GetLocation)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/sd-config?service=mgr-prometheus", nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if got := <-upstreamQuery; got != "service=mgr-prometheus" {
		t.Errorf("upstream query = %q, want service=mgr-prometheus", got)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response body: %v", err)
	}
	if string(body) != `[{"labels":{},"targets":["atlas.cheetahfox.com:9283"]}]` {
		t.Errorf("response body = %s, want rewritten target response", body)
	}
}

// withHosts replaces the locator's host table, and the dashboard configuration, for the
// duration of a test. Previous state is restored afterwards.
func withHosts(t *testing.T, hosts map[string]*cephlocator.Host) {
	t.Helper()

	originalHosts := cephlocator.Hosts
	originalDomain := config.HostDomain
	originalPort := config.DashboardPort
	originalScheme := config.DashboardScheme

	cephlocator.Hosts = hosts

	t.Cleanup(func() {
		cephlocator.Hosts = originalHosts
		config.HostDomain = originalDomain
		config.DashboardPort = originalPort
		config.DashboardScheme = originalScheme
	})
}

func TestDashboardUrl(t *testing.T) {
	tests := []struct {
		name       string
		hostname   string
		hostDomain string
		port       string
		scheme     string
		want       string
		wantErr    bool
	}{
		{
			name:     "address gets default scheme and port",
			hostname: "192.168.66.69",
			want:     "https://192.168.66.69:8443/",
		},
		{
			name:     "hostname is used as configured",
			hostname: "merope.cluster",
			want:     "https://merope.cluster:8443/",
		},
		{
			name:       "host domain replaces the hostname suffix",
			hostname:   "merope.pleaides",
			hostDomain: "cheetahfox.com",
			want:       "https://merope.cheetahfox.com:8443/",
		},
		{
			name:       "host domain leaves addresses alone",
			hostname:   "192.168.66.69",
			hostDomain: "cheetahfox.com",
			want:       "https://192.168.66.69:8443/",
		},
		{
			name:     "configured scheme and port win",
			hostname: "192.168.66.69",
			port:     "9000",
			scheme:   "http",
			want:     "http://192.168.66.69:9000/",
		},
		{
			name:     "ipv6 addresses are bracketed",
			hostname: "fd00::10",
			want:     "https://[fd00::10]:8443/",
		},
		{
			name:       "invalid host domain is rejected",
			hostname:   "merope.pleaides",
			hostDomain: "bad/domain",
			wantErr:    true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			withHosts(t, map[string]*cephlocator.Host{})
			config.HostDomain = test.hostDomain
			if test.port != "" {
				config.DashboardPort = test.port
			}
			if test.scheme != "" {
				config.DashboardScheme = test.scheme
			}

			got, err := dashboardUrl(test.hostname)
			if test.wantErr {
				if err == nil {
					t.Fatalf("dashboardUrl(%q) expected an error, got %q", test.hostname, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("dashboardUrl(%q) error = %v", test.hostname, err)
			}
			if got != test.want {
				t.Errorf("dashboardUrl(%q) = %q, want %q", test.hostname, got, test.want)
			}
		})
	}
}

func TestRedirectDashboard(t *testing.T) {
	withHosts(t, map[string]*cephlocator.Host{
		"atlas": {HostUrl: "http://atlas.internal:8765/sd/prometheus/sd-config?service=node-exporter", Active: true},
		"maia":  {HostUrl: "http://maia.internal:8765/sd/prometheus/sd-config?service=node-exporter", Active: false},
	})

	app := fiber.New()
	app.Get("/dashboard", RedirectDashboard)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/dashboard", nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusFound)
	}
	if got, want := resp.Header.Get("Location"), "https://atlas.internal:8443/"; got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestRedirectDashboardWithoutActiveHost(t *testing.T) {
	withHosts(t, map[string]*cephlocator.Host{
		"atlas": {HostUrl: "http://atlas.internal:8765/sd/prometheus/sd-config", Active: false},
	})

	app := fiber.New()
	app.Get("/dashboard", RedirectDashboard)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/dashboard", nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
	if got := resp.Header.Get("Location"); got != "" {
		t.Errorf("Location = %q, want no redirect target", got)
	}
}

func TestGetDashboardReturnsUrl(t *testing.T) {
	withHosts(t, map[string]*cephlocator.Host{
		"atlas": {HostUrl: "http://atlas.internal:8765/sd/prometheus/sd-config", Active: true},
	})

	app := fiber.New()
	app.Get("/api/v1/dashboard", GetDashboard)

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode response body: %v", err)
	}
	if got, want := body["url"], "https://atlas.internal:8443/"; got != want {
		t.Errorf("url = %q, want %q", got, want)
	}
}
