//go:build !windows

package main

func claimInstance(string) (func(), bool, error) { return nil, false, nil }
func windowsPortUnavailable(error) bool          { return false }
func showStartupError(string)                    {}
func openPanel(string) error                     { return nil }
