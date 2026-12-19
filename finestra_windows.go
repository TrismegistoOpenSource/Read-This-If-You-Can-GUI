// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// nascondiFinestra: su Windows il motore è un programma da console; senza questo a ogni lettura si aprirebbe una
// finestra nera (CREATE_NO_WINDOW).
func nascondiFinestra(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
