//go:build linux || freebsd

package main

import (
	"testing"
)

func TestListInitServices(t *testing.T) {
	services, err := listInitServices()
	if err != nil {
		t.Skipf("Skipping init service test: %v", err)
	}

	if len(services) == 0 {
		t.Skip("Skipping init service test: no init scripts found")
	}

	t.Logf("Found %d init services", len(services))

	running, output := initServiceStatus(services[0])
	t.Logf("Service %s running: %v, output: %s", services[0], running, output)
}
