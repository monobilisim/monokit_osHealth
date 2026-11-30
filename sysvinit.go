//go:build linux || freebsd

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	lib "github.com/monobilisim/monokit_lib"
	"github.com/rs/zerolog"
)

func CheckSysVInit(logger zerolog.Logger) {
	var moduleName string = "sysvinit"

	if runtime.GOOS == "freebsd" {
		moduleName = "rcd"
	}

	logger.Info().Msg("systemctl command not found, checking init services...")

	services, err := listInitServices()
	if err != nil {
		logger.Error().Err(err).Msg("Failed to list init services")
		return
	}

	for _, serviceName := range services {
		matched := false
		for _, pattern := range lib.OsHealthConfig.ServiceHealthAlarm.Services {
			if match, _ := filepath.Match(pattern, serviceName); match {
				matched = true
				break
			}
		}

		if !matched {
			continue
		}

		running, statusOutput := initServiceStatus(serviceName)

		serviceState := "stopped"
		if running {
			serviceState = "running"
		}
		lib.ReportCheck(lib.Check{Section: "Services", Name: serviceName, OK: running, Value: serviceState, Expected: "running"})

		service := lib.SystemdUnit{
			ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
			Hostname:          lib.GlobalConfig.Hostname,
			Name:              serviceName,
			LoadState:         "loaded",
			ActiveState:       "inactive",
			SubState:          "stopped",
		}

		if running {
			service.ActiveState = "active"
			service.SubState = "running"
		}

		var existingService lib.SystemdUnit
		// using Take, First or Scan logs out "no record found"
		tx := lib.DB.Model(&lib.SystemdUnit{}).Where("name = ? AND project_identifier = ?", serviceName, lib.GlobalConfig.ProjectIdentifier).Find(&existingService)
		if tx.Error != nil {
			logger.Error().Err(tx.Error).Msg("Failed to check if service exists in database")
		}

		if tx.RowsAffected == 0 {
			err := lib.DB.Create(&service).Error

			if err != nil {
				logger.Error().Err(err).Msgf("Failed to insert %s into database", serviceName)
			}
			continue
		}

		serviceModule := fmt.Sprintf("%s-service", serviceName)
		issueSubject := fmt.Sprintf("%s için %s servisi çalışmıyor", lib.GlobalConfig.Hostname, serviceName)

		if service.ActiveState != "active" && existingService.ActiveState == "active" {
			logger.Debug().Msgf("Service %s is down. Current state: %s", serviceName, service.ActiveState)
			alarmMessage := fmt.Sprintf("[osHealth] - %s - Service %s is not running", lib.GlobalConfig.Hostname, serviceName)

			err := lib.SendZulipAlarm(alarmMessage, pluginName, moduleName, down)
			if err == nil {
				err = lib.DB.Model(&lib.SystemdUnit{}).Where("name = ? AND project_identifier = ?", serviceName, lib.GlobalConfig.ProjectIdentifier).Updates(service).Error

				if err != nil {
					logger.Error().Err(err).Msgf("Failed to update service %s in database", serviceName)
				}
			}

			lastIssue, err := lib.GetLastRedmineIssue(pluginName, serviceModule)

			if err != nil {
				logger.Error().Err(err).Msg("Failed to get last issue from database")
			}

			var issue lib.Issue

			if lastIssue.Status == up {
				issue = lib.Issue{
					ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
					Hostname:          lib.GlobalConfig.Hostname,
					Subject:           issueSubject,
					Notes:             fmt.Sprintf("Sorun devam ediyor"),
					StatusId:          lib.IssueStatus.Feedback,
					PriorityId:        lib.IssuePriority.Urgent,
					Service:           pluginName,
					Module:            serviceModule,
					Status:            down,
				}
			} else {
				issue = lib.Issue{
					ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
					Hostname:          lib.GlobalConfig.Hostname,
					Subject:           issueSubject,
					Description:       statusOutput,
					StatusId:          lib.IssueStatus.Feedback,
					PriorityId:        lib.IssuePriority.Urgent,
					Service:           pluginName,
					Module:            serviceModule,
					Status:            down,
				}
			}

			lib.CreateRedmineIssue(issue)
		}

		if service.ActiveState == "active" && existingService.ActiveState != "active" {
			logger.Debug().Msgf("Service %s is running again", serviceName)
			lastAlarm, err := lib.GetLastZulipAlarm(pluginName, moduleName)

			if err != nil {
				logger.Error().Err(err).Msg("Failed to get last alarm from database")
				return
			}

			if lastAlarm.Status == down {
				alarmMessage := fmt.Sprintf("[osHealth] - %s - Service %s is now running", lib.GlobalConfig.Hostname, serviceName)

				err := lib.SendZulipAlarm(alarmMessage, pluginName, moduleName, up)
				if err == nil {
					err = lib.DB.Model(&lib.SystemdUnit{}).Where("name = ? AND project_identifier = ?", serviceName, lib.GlobalConfig.ProjectIdentifier).Updates(service).Error

					if err != nil {
						logger.Error().Err(err).Msgf("Failed to update service %s in database", serviceName)
					}
				}
			}

			lastIssue, err := lib.GetLastRedmineIssue(pluginName, serviceModule)

			if lastIssue.Status == down {
				issue := lib.Issue{
					ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
					Hostname:          lib.GlobalConfig.Hostname,
					Subject:           issueSubject,
					Notes:             fmt.Sprintf("Sorun çözüldü servis tekrar çalışıyor"),
					StatusId:          lib.IssueStatus.Closed,
					PriorityId:        lib.IssuePriority.Urgent,
					Service:           pluginName,
					Module:            serviceModule,
					Status:            up,
				}

				lib.CreateRedmineIssue(issue)
			}
		}
	}
}

// linux systems without systemd keep init scripts under /etc/init.d,
// freebsd lists enabled rc.d services with `service -e`
func listInitServices() ([]string, error) {
	var services []string

	if runtime.GOOS == "freebsd" {
		out, err := exec.Command("service", "-e").Output()
		if err != nil {
			return nil, err
		}

		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			services = append(services, filepath.Base(line))
		}

		return services, nil
	}

	entries, err := os.ReadDir("/etc/init.d")
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		services = append(services, entry.Name())
	}

	return services, nil
}

func initServiceStatus(serviceName string) (bool, string) {
	statusArg := "status"

	// onestatus reports the real state even if the service is not enabled in rc.conf
	if runtime.GOOS == "freebsd" {
		statusArg = "onestatus"
	}

	out, err := exec.Command("service", serviceName, statusArg).CombinedOutput()

	return err == nil, string(out)
}
