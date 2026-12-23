//go:build !windows

package main

import "os/exec"

// Заглушки, чтобы тесты логики шли и не на Windows.
var page string

func hideWindow(*exec.Cmd)             {}
func findWinget() string               { return "" }
func openFile(string)                  {}
func openURL(string)                   {}
func copyText(string) error            { return nil }
func readTheme() string                { return "system" }
func saveTheme(string) error           { return nil }
func restartAsAdmin() bool             { return false }
func installWinget(func(string)) error { return nil }
func main()                            {}
