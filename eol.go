package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	lib "github.com/monobilisim/monokit_lib"
	"github.com/rs/zerolog"
)

// endoflife.date product slugs for the applications we track versions of,
// applications without a page on endoflife.date are not listed
var eolProducts = map[string]string{
	"Asterisk":   "asterisk",
	"Caddy":      "caddy",
	"Docker":     "docker-engine",
	"HAProxy":    "haproxy",
	"Jenkins":    "jenkins",
	"MariaDB":    "mariadb",
	"MongoDB":    "mongodb",
	"MySQL":      "mysql",
	"Nginx":      "nginx",
	"OPNsense":   "opnsense",
	"PBS":        "proxmox-backup-server",
	"PMG":        "proxmox-mail-gateway",
	"PVE":        "proxmox-ve",
	"PostgreSQL": "postgresql",
	"Prometheus": "prometheus",
	"RabbitMQ":   "rabbitmq",
	"Redis":      "redis",
	"Valkey":     "valkey",
	"Vault":      "hashicorp-vault",
	"Zabbix":     "zabbix",
	"Zimbra":     "zimbra",
}

type EOLCycle struct {
	Cycle string `json:"cycle"`
	// eol is either a date string, or a bool when the product has no date yet
	EOL json.RawMessage `json:"eol"`
}

func CheckEndOfLife(logger zerolog.Logger) {
	var moduleName string = "eol"

	lastRun := lib.GetLastCronInterval("osHealth-eol-check")
	if lastRun.LastRun != nil && time.Since(*lastRun.LastRun) < 24*time.Hour {
		logger.Debug().Msg("EOL check ran in the last 24 hours, skipping")
		return
	}

	logger.Info().Msg("Starting end of life monitoring...")

	var versions []lib.Version
	err := lib.DB.Model(&lib.Version{}).Where("status = ?", "installed").Find(&versions).Error
	if err != nil {
		logger.Error().Err(err).Msg("Failed to get versions from database")
		return
	}

	for _, version := range versions {
		product, tracked := eolProducts[version.Name]
		if !tracked || version.Version == "" {
			continue
		}

		cycles, err := fetchEOLCycles(product)
		if err != nil {
			logger.Debug().Err(err).Str("product", product).Msg("Failed to fetch EOL information")
			continue
		}

		cycle, eolDate := matchEOLCycle(cycles, version.Version)
		if cycle == "" || eolDate == "" {
			continue
		}

		lib.ReportCheck(lib.Check{
			Section:  "End of Life",
			Name:     version.Name + " " + version.Version,
			OK:       false,
			Value:    "end of life since " + eolDate,
			Expected: "supported release",
		})

		var existing EOLNotification
		// using Take, First or Scan logs out "no record found"
		tx := lib.DB.Model(&EOLNotification{}).Where("name = ? AND version = ? AND project_identifier = ?", version.Name, version.Version, lib.GlobalConfig.ProjectIdentifier).Find(&existing)
		if tx.Error != nil {
			logger.Error().Err(tx.Error).Str("application", version.Name).Msg("Failed to check EOL notification history")
			continue
		}

		if tx.RowsAffected > 0 {
			continue
		}

		alarmMessage := fmt.Sprintf("[osHealth] - %s - %s %s has reached end of life on %s", lib.GlobalConfig.Hostname, version.Name, version.Version, eolDate)

		err = lib.SendZulipAlarm(alarmMessage, pluginName, moduleName, down)
		if err == nil {
			lib.DB.Create(&EOLNotification{
				ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
				Hostname:          lib.GlobalConfig.Hostname,
				Name:              version.Name,
				Version:           version.Version,
			})
		}
	}

	lib.CreateOrUpdateCronInterval("osHealth-eol-check")
}

func fetchEOLCycles(product string) ([]EOLCycle, error) {
	client := &http.Client{Timeout: time.Second * 10}

	resp, err := client.Get(fmt.Sprintf("https://endoflife.date/api/%s.json", product))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("endoflife.date returned status code %d for %s", resp.StatusCode, product)
	}

	var cycles []EOLCycle
	err = json.NewDecoder(resp.Body).Decode(&cycles)
	if err != nil {
		return nil, err
	}

	return cycles, nil
}

// finds the release cycle the installed version belongs to and returns
// the cycle with its EOL date when that date has already passed
func matchEOLCycle(cycles []EOLCycle, version string) (string, string) {
	for _, cycle := range cycles {
		if version != cycle.Cycle && !strings.HasPrefix(version, cycle.Cycle+".") {
			continue
		}

		var eolBool bool
		if json.Unmarshal(cycle.EOL, &eolBool) == nil {
			if eolBool {
				return cycle.Cycle, "an unspecified date"
			}
			return "", ""
		}

		var eolDateStr string
		if json.Unmarshal(cycle.EOL, &eolDateStr) == nil {
			eolDate, err := time.Parse("2006-01-02", eolDateStr)
			if err != nil {
				return "", ""
			}

			if time.Now().After(eolDate) {
				return cycle.Cycle, eolDateStr
			}
		}

		return "", ""
	}

	return "", ""
}
