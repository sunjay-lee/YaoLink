package main

import (
	"errors"
	"fmt"
)

func open(s string)        { fmt.Println(s) }
func alert(s string)       { fmt.Println(s) }
func runUI(h *hub)         { <-h.Quit }
func press(key byte) error { return errors.New("系统媒体键只在 Windows 下可用") }

func activateFullscreen() error { return errors.New("全屏快捷键仅支持 Windows") }

func startupState() (bool, error)             { return false, errors.New("仅 Windows 可用") }
func setStartup(on bool) error                { return errors.New("仅 Windows 可用") }
func confirmTray(hwnd uintptr, s string) bool { return false }
