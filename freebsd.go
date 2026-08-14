//go:build freebsd

package main

import (
	"github.com/rs/zerolog"
)

func CheckSystemInit(logger zerolog.Logger) {
	CheckSysVInit(logger)
}
