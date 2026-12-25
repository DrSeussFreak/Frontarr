//go:build !linux

package main

// Outside Linux (the Mac app runs the server itself) there is nothing to give up.
func dropRoot() {}
