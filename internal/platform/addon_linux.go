package platform

import "errors"

func RunLoginTask(op, ip string)           { Alert("请使用 Windows 版") }
func RequestLoginTask(op, ip string) error { return errors.New("请使用 Windows 版") }
func UnlockState() LoginState              { return LoginState{State: "unavailable", Pairing: "unknown"} }
