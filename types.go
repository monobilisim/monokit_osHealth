package main

import (
	"gorm.io/gorm"
)

// keeps the last reported usage percent per mountpoint so Redmine only gets a note when usage grows
type DiskUsageTracking struct {
	gorm.Model
	ProjectIdentifier string `gorm:"text"`
	Hostname          string `gorm:"text"`
	Mountpoint        string `gorm:"text"`
	UsedPct           int    `gorm:"int"`
}

// remembers which application versions were already reported as end of life
type EOLNotification struct {
	gorm.Model
	ProjectIdentifier string `gorm:"text"`
	Hostname          string `gorm:"text"`
	Name              string `gorm:"text"`
	Version           string `gorm:"text"`
}

type ProcUsage struct {
	Pid  int32
	Name string
	CPU  float64
	RAM  float32
}

type DiskInfo struct {
	Device     string
	Mountpoint string
	Used       string
	Total      string
	UsedPct    float64
	Fstype     string
}

type ZFSPoolHealth struct {
	Name   string
	Health string
}

type ZFSPoolCapacity struct {
	Name     string
	Capacity int
}

type ApplicationVersion struct {
	Name    string
	Version string
}

type PowerStatus struct {
	Action            string // "shutdown", "restart", "none"
	ScheduledAt       string // ISO 8601 timestamp if scheduled
	Uptime            string // System uptime
	RecentlyRestarted bool
}
