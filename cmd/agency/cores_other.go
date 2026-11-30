//go:build !linux

package main

// allowCores does nothing off Linux.
func allowCores(int) {}
