package main

import (
	"fmt"
	"sort"
	"time"

	lib "github.com/monobilisim/monokit_lib"
	"github.com/rs/zerolog"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
)

func CheckSystemRAM(logger zerolog.Logger) {
	var moduleName string = "memory"

	logger.Info().Msg("Starting RAM monitoring...")

	vm, err := mem.VirtualMemory()
	if err != nil {
		logger.Error().Err(err).Msg("Failed to get virtual memory stats")
		return
	}

	// vm.UsedPercent  this does not work while actual usage is 13% it says 90% because of cached and buffered memory
	actualUsedPercent := float64(vm.Total-vm.Available) / float64(vm.Total) * 100
	logger.Debug().Msgf("RAM usage %.2f", actualUsedPercent)

	lib.ReportCheck(lib.Check{
		Section:  "System Load and RAM",
		Name:     "RAM Usage",
		OK:       actualUsedPercent < float64(lib.OsHealthConfig.RamUsageAlarm.Limit),
		Value:    fmt.Sprintf("%.0f%%", actualUsedPercent),
		Expected: fmt.Sprintf("< %d%%", lib.OsHealthConfig.RamUsageAlarm.Limit),
	})

	if actualUsedPercent >= float64(lib.OsHealthConfig.RamUsageAlarm.Limit) {
		alarmMessage := fmt.Sprintf("[osHealth] - %s - RAM usage has been more than %d%% (%.2f%%) for last %d minutes", lib.GlobalConfig.Hostname, lib.OsHealthConfig.RamUsageAlarm.Limit, actualUsedPercent, lib.GlobalConfig.ZulipAlarm.Interval)

		if lib.OsHealthConfig.RamUsageAlarm.TopProcesses.Enabled {
			processes, err := process.Processes()
			var usages []ProcUsage

			if err != nil {
				logger.Error().Err(err).Msg("Failed to get processes")
			} else {

				for _, p := range processes {
					_, _ = p.MemoryPercent()
				}
				time.Sleep(time.Second)

				for _, p := range processes {
					memPercent, err := p.MemoryPercent()
					if err != nil {
						continue
					}

					cpuPercent, _ := p.CPUPercent()
					name, _ := p.Name()

					usages = append(usages, ProcUsage{
						Pid:  p.Pid,
						Name: name,
						CPU:  cpuPercent,
						RAM:  memPercent,
					})
				}

				sort.Slice(usages, func(i, j int) bool {
					return usages[i].RAM > usages[j].RAM
				})

				alarmMessage += "\n\nTop RAM consuming processes:\n\n"
				alarmMessage += "| PID | NAME | CPU% | RAM% |\n"
				alarmMessage += "| --- | --- | --- | --- |\n"
				for i, u := range usages {
					if i >= lib.OsHealthConfig.RamUsageAlarm.TopProcesses.Processes {
						break
					}
					alarmMessage += fmt.Sprintf("| %d | %s | %.2f | %.2f |\n", u.Pid, u.Name, u.CPU, u.RAM)
				}
			}
		}

		lib.SendZulipAlarm(alarmMessage, pluginName, moduleName, down)

		lastIssue, err := lib.GetLastRedmineIssue(pluginName, moduleName)

		if err != nil {
			lib.Logger.Error().Err(err).Msg("Failed to get last issue from database")
			return
		}

		var issue lib.Issue

		if lastIssue.Status == up {
			issue = lib.Issue{
				ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
				Hostname:          lib.GlobalConfig.Hostname,
				Subject:           fmt.Sprintf("%s için RAM kullanımı %d%% üstüne çıktı", lib.GlobalConfig.Hostname, lib.OsHealthConfig.RamUsageAlarm.Limit),
				Notes:             fmt.Sprintf("Sorun devam ediyor, RAM kullanımı %.2f%%", actualUsedPercent),
				StatusId:          lib.IssueStatus.Feedback,
				PriorityId:        lib.IssuePriority.Urgent,
				Service:           pluginName,
				Module:            moduleName,
				Status:            down,
			}
		} else {
			issue = lib.Issue{
				ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
				Hostname:          lib.GlobalConfig.Hostname,
				Subject:           fmt.Sprintf("%s için RAM kullanımı %d%% üstüne çıktı", lib.GlobalConfig.Hostname, lib.OsHealthConfig.RamUsageAlarm.Limit),
				Description:       alarmMessage,
				StatusId:          lib.IssueStatus.Feedback,
				PriorityId:        lib.IssuePriority.Urgent,
				Service:           pluginName,
				Module:            moduleName,
				Status:            down,
			}
		}

		lib.CreateRedmineIssue(issue)
	} else {
		lastIssue, err := lib.GetLastRedmineIssue(pluginName, moduleName)

		if err != nil {
			lib.Logger.Error().Err(err).Msg("Failed to get last issue from database")
			return
		}

		lastAlarm, err := lib.GetLastZulipAlarm(pluginName, moduleName)

		if err != nil {
			lib.Logger.Error().Err(err).Msg("Failed to get last RAM alarm from database")
			return
		}

		if lastIssue.Status == down {
			issue := lib.Issue{
				ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
				Hostname:          lib.GlobalConfig.Hostname,
				Subject:           fmt.Sprintf("%s için RAM kullanımı %d%% üstüne çıktı", lib.GlobalConfig.Hostname, lib.OsHealthConfig.RamUsageAlarm.Limit),
				Notes:             fmt.Sprintf("RAM kullanımı normale döndü (%.2f%%)", actualUsedPercent),
				PriorityId:        lib.IssuePriority.Urgent,
				StatusId:          lib.IssueStatus.Closed,
				Service:           pluginName,
				Module:            moduleName,
				Status:            up,
			}

			lib.Logger.Debug().Msgf("Creating Redmine issue: %+v", issue)

			lib.CreateRedmineIssue(issue)
		}

		if lastAlarm.Status == down {
			alarmMessage := fmt.Sprintf("[osHealth] - %s - RAM usage is back to normal", lib.GlobalConfig.Hostname)

			lib.SendZulipAlarm(alarmMessage, pluginName, moduleName, up)
		}
	}
}
