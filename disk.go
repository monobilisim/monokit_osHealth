package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	lib "github.com/monobilisim/monokit_lib"
	"github.com/rs/zerolog"
	"github.com/shirou/gopsutil/v4/disk"
)

// removed "zfs" filesystem type because it is handled in zfs.go
var supportedFilesystems = []string{"ext4", "ext3", "ext2", "xfs", "btrfs", "fat32", "vfat"}

func CheckSystemDisk(logger zerolog.Logger) {
	var moduleName string = "disk"

	logger.Info().Msg("Starting Disk Usage monitoring...")

	if !lib.OsHealthConfig.DiskUsageAlarm.Enabled {
		logger.Debug().Msg("Disk usage alarm is disabled")
		return
	}

	diskPartitions, err := disk.Partitions(true)
	if err != nil {
		logger.Error().Err(err).Msg("Failed to get disk partitions")
		lib.ReportCheck(lib.Check{Section: "Disk Usage", Name: "partitions", OK: false, Value: err.Error()})
		return
	}

	diskLimit := float64(lib.OsHealthConfig.DiskUsageAlarm.Limit)

	var exceededDiskInfos []DiskInfo
	var allDiskInfos []DiskInfo

	for _, partition := range diskPartitions {
		if !slices.Contains(supportedFilesystems, partition.Fstype) {
			continue
		}

		usage, err := disk.Usage(partition.Mountpoint)
		if err != nil {
			logger.Error().Err(err).Str("mountpoint", partition.Mountpoint).Msg("Failed to get disk usage")
			lib.ReportCheck(lib.Check{Section: "Disk Usage", Name: partition.Mountpoint, OK: false, Value: err.Error()})
			continue
		}

		lib.ReportCheck(lib.Check{
			Section:  "Disk Usage",
			Name:     partition.Mountpoint,
			OK:       usage.UsedPercent <= diskLimit,
			Value:    fmt.Sprintf("%.0f%% (%s / %s)", usage.UsedPercent, formatBytes(usage.Used), formatBytes(usage.Total)),
			Expected: fmt.Sprintf("≤ %.0f%%", diskLimit),
		})

		logger.Debug().
			Str("mountpoint", partition.Mountpoint).
			Float64("usage_percent", math.Round(usage.UsedPercent)).
			Msg("Disk usage information")

		diskInfo := DiskInfo{
			Device:     partition.Device,
			Mountpoint: partition.Mountpoint,
			Used:       formatBytes(usage.Used),
			Total:      formatBytes(usage.Total),
			UsedPct:    usage.UsedPercent,
			Fstype:     partition.Fstype,
		}

		allDiskInfos = append(allDiskInfos, diskInfo)

		if usage.UsedPercent > float64(lib.OsHealthConfig.DiskUsageAlarm.Limit) {
			exceededDiskInfos = append(exceededDiskInfos, diskInfo)
		}
	}

	var previousTrackings []DiskUsageTracking
	lib.DB.Where("project_identifier = ? AND hostname = ?", lib.GlobalConfig.ProjectIdentifier, lib.GlobalConfig.Hostname).Find(&previousTrackings)

	trackedMounts := make(map[string]int)
	for _, t := range previousTrackings {
		trackedMounts[t.Mountpoint] = t.UsedPct
	}

	exceededMounts := make(map[string]bool)
	for _, di := range exceededDiskInfos {
		exceededMounts[di.Mountpoint] = true
	}

	var recoveredMounts []string
	var growingMounts []string
	var newExceeded []string

	for mount := range trackedMounts {
		if !exceededMounts[mount] {
			recoveredMounts = append(recoveredMounts, mount)
		}
	}

	for _, di := range exceededDiskInfos {
		currentPct := int(math.Round(di.UsedPct))
		if prevPct, exists := trackedMounts[di.Mountpoint]; exists {
			if currentPct > prevPct {
				growingMounts = append(growingMounts, di.Mountpoint)
			}
		} else {
			newExceeded = append(newExceeded, di.Mountpoint)
		}
	}

	buildTable := func() string {
		headers := []string{"Device", "Mount", "Usage", "Total", "Status"}
		var rows [][]string
		for _, di := range allDiskInfos {
			status := ""
			if exceededMounts[di.Mountpoint] {
				status = "🔴"
			} else if slices.Contains(recoveredMounts, di.Mountpoint) {
				status = "🟢"
			}
			rows = append(rows, []string{di.Device, di.Mountpoint, fmt.Sprintf("%.1f%%", di.UsedPct), fmt.Sprintf("%s/%s", di.Used, di.Total), status})
		}
		return lib.CreateMarkdownTable(headers, rows)
	}

	changed := len(growingMounts) > 0 || len(newExceeded) > 0 || len(recoveredMounts) > 0

	if len(exceededDiskInfos) > 0 {
		for _, di := range exceededDiskInfos {
			currentPct := int(math.Round(di.UsedPct))
			var tracking DiskUsageTracking
			tx := lib.DB.Model(&DiskUsageTracking{}).Where("mountpoint = ? AND project_identifier = ?", di.Mountpoint, lib.GlobalConfig.ProjectIdentifier).Find(&tracking)
			if tx.Error != nil {
				logger.Error().Err(tx.Error).Str("mountpoint", di.Mountpoint).Msg("Failed to check disk usage tracking")
				continue
			}
			if tx.RowsAffected == 0 {
				lib.DB.Create(&DiskUsageTracking{
					ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
					Hostname:          lib.GlobalConfig.Hostname,
					Mountpoint:        di.Mountpoint,
					UsedPct:           currentPct,
				})
			} else if currentPct > tracking.UsedPct {
				lib.DB.Model(&DiskUsageTracking{}).Where("mountpoint = ? AND project_identifier = ?", di.Mountpoint, lib.GlobalConfig.ProjectIdentifier).Update("used_pct", currentPct)
			}
		}

		for _, mount := range recoveredMounts {
			lib.DB.Where("mountpoint = ? AND project_identifier = ?", mount, lib.GlobalConfig.ProjectIdentifier).Delete(&DiskUsageTracking{})
		}

		table := buildTable()
		alarmMessage := "[osHealth] - " + lib.GlobalConfig.Hostname + " - Disk usage exceeded " + strconv.Itoa(lib.OsHealthConfig.DiskUsageAlarm.Limit) + "% on the following partitions:\n\n" + table

		lib.SendZulipAlarm(alarmMessage, pluginName, moduleName, down)

		lastIssue, err := lib.GetLastRedmineIssue(pluginName, moduleName)
		if err != nil {
			lib.Logger.Error().Err(err).Msg("Failed to get last issue from database")
			return
		}

		if !changed && lastIssue.Status == down {
			logger.Debug().Msg("Disk usage did not change since the last report, skipping Redmine note")
			return
		}

		var notes string
		if len(recoveredMounts) > 0 && (len(growingMounts) > 0 || len(newExceeded) > 0) {
			notes = "Bazı bölümler normale döndü, bazıları hâlâ limiti aşıyor.\n\n" + table
		} else if len(recoveredMounts) > 0 {
			notes = "Bazı bölümler normale döndü.\n\n" + table
		} else {
			notes = "Disk doluluğu artıyor.\n\n" + table
		}

		var issue lib.Issue
		if lastIssue.Status == up {
			issue = lib.Issue{
				ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
				Hostname:          lib.GlobalConfig.Hostname,
				Subject:           fmt.Sprintf("%s için disk doluluk seviyesi %d%% üstüne çıktı", lib.GlobalConfig.Hostname, lib.OsHealthConfig.DiskUsageAlarm.Limit),
				Description:       alarmMessage,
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
				Subject:           fmt.Sprintf("%s için disk doluluk seviyesi %d%% üstüne çıktı", lib.GlobalConfig.Hostname, lib.OsHealthConfig.DiskUsageAlarm.Limit),
				Notes:             notes,
				StatusId:          lib.IssueStatus.Feedback,
				PriorityId:        lib.IssuePriority.Urgent,
				Service:           pluginName,
				Module:            moduleName,
				Status:            down,
			}
		}

		lib.CreateRedmineIssue(issue)
	} else {
		if len(previousTrackings) == 0 {
			logger.Debug().Msg("No exceeded disks and no previous trackings, nothing to do")
			return
		}

		lib.DB.Where("project_identifier = ? AND hostname = ?", lib.GlobalConfig.ProjectIdentifier, lib.GlobalConfig.Hostname).Delete(&DiskUsageTracking{})

		table := buildTable()

		lastIssue, err := lib.GetLastRedmineIssue(pluginName, moduleName)
		if err != nil {
			lib.Logger.Error().Err(err).Msg("Failed to get last issue from database")
			return
		}

		if lastIssue.Status == down {
			issue := lib.Issue{
				ProjectIdentifier: lib.GlobalConfig.ProjectIdentifier,
				Hostname:          lib.GlobalConfig.Hostname,
				Subject:           fmt.Sprintf("%s için disk doluluk seviyesi %d%% üstüne çıktı", lib.GlobalConfig.Hostname, lib.OsHealthConfig.DiskUsageAlarm.Limit),
				Notes:             "Disk doluluğu limitin altına indi.\n\n" + table,
				PriorityId:        lib.IssuePriority.Urgent,
				StatusId:          lib.IssueStatus.Closed,
				Service:           pluginName,
				Module:            moduleName,
				Status:            up,
			}
			lib.CreateRedmineIssue(issue)
		}

		lastAlarm, err := lib.GetLastZulipAlarm(pluginName, moduleName)
		if err != nil {
			logger.Error().Err(err).Msg("Failed to get last alarm from database")
			return
		}

		if lastAlarm.Status == down {
			alarmMessage := "[osHealth] - " + lib.GlobalConfig.Hostname + " - Disk usage is back under " + strconv.Itoa(lib.OsHealthConfig.DiskUsageAlarm.Limit) + "%\n\n" + table
			lib.SendZulipAlarm(alarmMessage, pluginName, moduleName, up)
		}
	}
}

// formatBytes converts bytes to human readable format
func formatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
