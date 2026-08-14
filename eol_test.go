package main

import (
	"encoding/json"
	"testing"
	"time"

	lib "github.com/monobilisim/monokit_lib"
)

func TestMatchEOLCycle(t *testing.T) {
	cycles := []EOLCycle{
		{Cycle: "17", EOL: json.RawMessage(`"2029-11-08"`)},
		{Cycle: "16", EOL: json.RawMessage(`"2028-11-09"`)},
		{Cycle: "12", EOL: json.RawMessage(`"2024-11-14"`)},
		{Cycle: "1.18", EOL: json.RawMessage(`true`)},
		{Cycle: "1.28", EOL: json.RawMessage(`false`)},
	}

	tests := []struct {
		version     string
		expectedEOL string
		expectedHit bool
	}{
		{"12.4", "2024-11-14", true},
		{"12", "2024-11-14", true},
		{"16.1", "", false},
		{"1.18.0", "an unspecified date", true},
		{"1.28.3", "", false},
		{"99.9", "", false},
		{"120.1", "", false},
	}

	for _, tt := range tests {
		cycle, eolDate := matchEOLCycle(cycles, tt.version)

		if tt.expectedHit && cycle == "" {
			t.Errorf("Expected version %s to match an EOL cycle, got none", tt.version)
		}

		if !tt.expectedHit && cycle != "" {
			t.Errorf("Expected version %s to not match an EOL cycle, got %s", tt.version, cycle)
		}

		if eolDate != tt.expectedEOL {
			t.Errorf("Expected EOL date '%s' for version %s, got '%s'", tt.expectedEOL, tt.version, eolDate)
		}
	}
}

func TestCheckEndOfLifeThrottle(t *testing.T) {
	lib.InitConfig(configFiles...)
	lib.InitializeDatabase()
	lib.DB.AutoMigrate(&EOLNotification{})

	moduleName := "eol"

	lib.CreateOrUpdateCronInterval("osHealth-eol-check")

	CheckEndOfLife(lib.Logger)

	lastRun := lib.GetLastCronInterval("osHealth-eol-check")
	if lastRun.LastRun == nil {
		t.Fatal("Expected EOL check cron interval to have a last run time")
	}

	if time.Since(*lastRun.LastRun) > time.Minute {
		t.Errorf("Expected EOL check to be throttled, but last run was updated: %v", lastRun.LastRun)
	}

	alarm, _ := lib.GetLastZulipAlarm(pluginName, moduleName)
	if alarm.Content != "" {
		t.Errorf("Expected no EOL alarm during throttled run, got: %s", alarm.Content)
	}
}
