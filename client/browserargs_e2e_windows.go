//go:build e2e

package main

// Lets e2e/windows.mjs control the window. Never in the program that is
// installed, where it would let other programs do the same.
var browserArgs = []string{"--remote-debugging-port=9222"}

// Where e2e/windows.mjs pretends to be GitHub.
const releasesURL = "http://127.0.0.1:8071"
