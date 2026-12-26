//go:build e2e

package main

// Lets e2e/windows.mjs control the window. Never in the program that is
// installed, where it would let other programs do the same.
var browserArgs = []string{"--remote-debugging-port=9222"}
