//go:build !e2e

package main

import "time"

var browserArgs []string

const (
	releasesURL    = "" // GitHub's own
	updateInterval = time.Hour
)
