// SPDX-License-Identifier: MIT

//go:build !windows

package main

import "os/exec"

// nascondiFinestra: serve solo su Windows (finestra_windows.go).
func nascondiFinestra(*exec.Cmd) {}
