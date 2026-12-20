//go:build !windows

package main

func hasConsole() bool {
	return true
}

func showFatalError(_ error, _ string) {}
