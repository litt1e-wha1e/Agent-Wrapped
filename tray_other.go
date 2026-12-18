//go:build !windows && !linux && (!darwin || !cgo)

package main

import "sync/atomic"

type trayState struct{ available atomic.Bool }

func (*trayState) run(*App)      {}
func (*trayState) update(string) {}
func (*trayState) stop()         {}
func showStartupError()          {}
