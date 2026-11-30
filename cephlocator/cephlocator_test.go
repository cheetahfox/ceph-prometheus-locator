package cephlocator

import "testing"

func TestGetActiveHost(t *testing.T) {
	originalHosts := Hosts
	defer func() {
		Hosts = originalHosts
	}()

	Hosts = map[string]*Host{
		"atlas": {HostUrl: "http://atlas.internal:8765/sd/prometheus/sd-config?service=node-exporter", HostName: "atlas"},
		"maia":  {HostUrl: "http://maia.internal:8765/sd/prometheus/sd-config?service=node-exporter", HostName: "maia", Active: true},
	}

	got, active, err := GetActiveHost()
	if err != nil {
		t.Fatalf("GetActiveHost() error = %v", err)
	}
	if !active {
		t.Error("GetActiveHost() active = false, want true")
	}
	if want := "maia.internal:8765/sd/prometheus/sd-config"; got != want {
		t.Errorf("GetActiveHost() = %q, want %q", got, want)
	}
}

func TestGetActiveHostname(t *testing.T) {
	originalHosts := Hosts
	defer func() {
		Hosts = originalHosts
	}()

	Hosts = map[string]*Host{
		"atlas": {HostUrl: "http://atlas.internal:8765/sd/prometheus/sd-config?service=node-exporter", HostName: "atlas"},
		"maia":  {HostUrl: "http://[fd00::10]:8765/sd/prometheus/sd-config?service=node-exporter", HostName: "maia", Active: true},
	}

	got, active, err := GetActiveHostname()
	if err != nil {
		t.Fatalf("GetActiveHostname() error = %v", err)
	}
	if !active {
		t.Error("GetActiveHostname() active = false, want true")
	}
	if want := "fd00::10"; got != want {
		t.Errorf("GetActiveHostname() = %q, want %q", got, want)
	}
}

func TestGetActiveHostWithoutConfiguredHosts(t *testing.T) {
	originalHosts := Hosts
	defer func() {
		Hosts = originalHosts
	}()

	Hosts = map[string]*Host{}

	for name, getActive := range map[string]func() (string, bool, error){
		"GetActiveHost":      GetActiveHost,
		"GetActiveHostnames": GetActiveHostname,
	} {
		_, active, err := getActive()
		if err == nil {
			t.Errorf("%s() expected an error when no hosts are configured", name)
		}
		if active {
			t.Errorf("%s() active = true, want false", name)
		}
	}
}

func TestGetActiveHostWithoutActiveHost(t *testing.T) {
	originalHosts := Hosts
	defer func() {
		Hosts = originalHosts
	}()

	Hosts = map[string]*Host{
		"atlas": {HostUrl: "http://atlas.internal:8765/sd/prometheus/sd-config", HostName: "atlas"},
	}

	for name, getActive := range map[string]func() (string, bool, error){
		"GetActiveHost":      GetActiveHost,
		"GetActiveHostnames": GetActiveHostname,
	} {
		got, active, err := getActive()
		if err != nil {
			t.Errorf("%s() error = %v, want no error when hosts exist but none are active", name, err)
		}
		if active {
			t.Errorf("%s() active = true, want false", name)
		}
		if got != "" {
			t.Errorf("%s() = %q, want empty string", name, got)
		}
	}
}
