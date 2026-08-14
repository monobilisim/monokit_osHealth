//go:build !linux && !freebsd

package main

import "github.com/rs/zerolog"

func CheckSystemInit(logger zerolog.Logger) {
	return
}
