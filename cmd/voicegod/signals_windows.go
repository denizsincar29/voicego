//go:build windows

package main

import "os"

// Nonexistent Windows signals must not accidentally register for all signals.
func notifyReloadSignal(ch chan<- os.Signal)  {}
func notifyProfileSignal(ch chan<- os.Signal) {}
