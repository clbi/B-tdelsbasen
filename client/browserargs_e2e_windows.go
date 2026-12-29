//go:build e2e

package main

import "time"

// Lets e2e/windows.mjs control the window. Never in the program that is
// installed, where it would let other programs do the same.
var browserArgs = []string{"--remote-debugging-port=9222"}

const (
	// Where e2e/windows.mjs pretends to be GitHub.
	releasesURL    = "http://127.0.0.1:8071"
	updateInterval = 2 * time.Second
)
