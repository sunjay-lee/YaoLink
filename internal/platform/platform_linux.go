package platform

import (
	"errors"
	"fmt"
)

func Open(s string)           { fmt.Println(s) }
func Alert(s string)          { fmt.Println(s) }
func RunTray(trayConfig Tray) { <-trayConfig.Quit }
func Press(key byte) error    { return errors.New("系统媒体键只在 Windows 下可用") }

func ActivateFullscreen() error { return errors.New("全屏快捷键仅支持 Windows") }

func StartupState() (bool, error)             { return false, errors.New("仅 Windows 可用") }
func SetStartup(on bool) error                { return errors.New("仅 Windows 可用") }
func ConfirmTray(hwnd uintptr, s string) bool { return false }
