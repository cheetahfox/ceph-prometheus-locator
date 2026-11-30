// Package config handles the configuration settings for the Ceph Prometheus Locator service.
package config

import (
	"encoding/json"
	"log"
	"os"
	"strconv"
)

var Urls = []Config{}
var Debug, Profile bool
var RefreshInterval int = 60
var HostDomain string

// The Ceph dashboard always listens on its own port on the active manager node, so
// it is configured separately from the service-discovery URLs in the config file.
var DashboardPort = "8443"
var DashboardScheme = "https"

type Config struct {
	HostUrl  string `json:"url"`
	HostName string `json:"hostname"`
}

// Load reads the runtime configuration from the environment and the host config file.
// It is called once from main before anything else uses this package; the package
// itself performs no work at import time so it can be used in tests.
func Load() error {
	HostDomain = os.Getenv("HOST_DOMAIN")
	if HostDomain != "" {
		log.Printf("Host domain set to %s\n", HostDomain)
	}
	if os.Getenv("DEBUG") == "true" {
		Debug = true
		log.Println("Debug mode is enabled")
	}
	if os.Getenv("PROFILE") == "true" {
		Profile = true
		log.Println("Profiling mode is enabled")
	}
	if interval := os.Getenv("REFRESH_INTERVAL"); interval != "" {
		if parsedInterval, err := strconv.Atoi(interval); err == nil {
			RefreshInterval = parsedInterval
			log.Printf("Refresh interval set to %d seconds\n", RefreshInterval)
		} else {
			log.Printf("Invalid REFRESH_INTERVAL value: %s, using default %d seconds\n", interval, RefreshInterval)
		}
	}
	if port := os.Getenv("DASHBOARD_PORT"); port != "" {
		if parsedPort, err := strconv.Atoi(port); err == nil && parsedPort > 0 && parsedPort <= 65535 {
			DashboardPort = port
			log.Printf("Dashboard port set to %s\n", DashboardPort)
		} else {
			log.Printf("Invalid DASHBOARD_PORT value: %s, using default %s\n", port, DashboardPort)
		}
	}
	if scheme := os.Getenv("DASHBOARD_SCHEME"); scheme != "" {
		if scheme == "http" || scheme == "https" {
			DashboardScheme = scheme
			log.Printf("Dashboard scheme set to %s\n", DashboardScheme)
		} else {
			log.Printf("Invalid DASHBOARD_SCHEME value: %s, using default %s\n", scheme, DashboardScheme)
		}
	}

	return readHosts()
}

// readHosts reads the configuration file and populates the Urls slice with the host configurations.
func readHosts() error {
	var configFile string
	if os.Getenv("LOCATOR_CONFIG") != "" {
		// If the environment variable is set, use it.
		configFile = os.Getenv("LOCATOR_CONFIG")
	} else {
		configFile = "config.json"
	}

	if _, err := os.Stat(configFile); os.IsNotExist(err) {
		// If the config file does not exist, return an error.
		return err
	}

	configData, err := os.ReadFile(configFile)
	if err != nil { // If there is an error reading the file, return it.
		log.Println("Error reading config file:", err)
		return err
	}

	err = json.Unmarshal(configData, &Urls)
	if err != nil {
		log.Println("Error unmarshalling config data:", err)
		return err
	}

	if Debug {
		for _, url := range Urls {
			log.Printf("Loaded URL: %s, Hostname: %s\n", url.HostUrl, url.HostName)
		}
	}

	return nil
}
