//go:build !windows

package main

// storeWindowVisible is only used on Windows, where the store opens an Edge app window.
func storeWindowVisible(port string) bool { return true }
