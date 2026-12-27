package manager

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
	"yaolink.local/unlock/internal/system"
)

// These are normal-user, display-only queries. No private installation files
// are opened. No browser-supplied name or path is used by the privileged task.
func WiredChoices() []string {
	var out []string
	for _, v := range available() {
		out = append(out, v.name)
	}
	return out
}
func LoginDisplay(root string) (bool, string) {
	if system.RegString(system.CP, "") != system.Label || !strings.EqualFold(system.RegString(system.Class, ""), filepath.Join(root, system.Provider)) {
		return false, ""
	}
	return true, system.RegString(system.Settings, "LastApproval")
}

func approve(title, details string, before viewState) error {
	yes, err := windows.MessageBox(0, system.Ptr(details+"\n\n确认继续吗？"), system.Ptr("YaoLink · "+title), 0x10134)
	if err != nil {
		return err
	}
	if yes != 6 {
		return errCancelled
	}
	return checkTarget(before)
}

func checkTarget(before viewState) error {
	if !sameTarget(before, snapshot()) {
		return errors.New("电脑、网卡或配对状态已变化，请返回电脑控制重新确认")
	}
	return nil
}
func operation(op, ip string) error {
	// An action on a previous installation also fills in any missing display
	// hint. Always take a fresh snapshot, even on cancellation or failure.
	defer func() { publishPairing(snapshot()) }()
	v := snapshot()
	if !taskAllowed(op, v) {
		if v.Patch && (op == "renew" || op == "enable" || op == "pair") {
			return errors.New("请先在电脑控制中更新登录服务，该更新保留原配对")
		}
		if v.Upgrade && op == "update" {
			return errors.New("此早期版本无法保留原授权，请卸载组件后重新安装并配对")
		}
		if v.Notice != "" {
			return errors.New(v.Notice)
		}
		if op == "enable" {
			return errors.New("请先在手机上完成配对和指纹验证")
		}
		return errors.New("当前状态不支持此操作，请返回电脑控制查看服务状态")
	}
	index := -1
	name := ""
	if op == "install" || op == "renew" {
		index = selectNetwork(v, ip)
		if index < 0 {
			return errors.New("未找到唯一匹配的实体网卡，请核对地址")
		}
		name = v.Networks[index]
	} else if ip != "" {
		return errors.New("不支持额外参数")
	}
	var title, detail string
	switch op {
	case "install":
		title = "安装开机与解锁"
		detail = "安装局域网登录组件。安装后可单独配对手机，指纹登录默认关闭。"
	case "renew":
		title = "重新配对"
		detail = "将撤销原手机的登录授权，关闭指纹登录并删除本机加密记录。新手机配对后需要重新启用。"
		if v.Upgrade {
			op = "upgrade"
			detail = "从" + v.Legacy + "升级。" + detail
		}
	case "pair":
		// Pair is never destructive, even if a stale page says unpaired.
		if !v.Paired && (v.Seconds == 0 || len(v.QR) == 0) {
			if err := change(op, index, name, v); err != nil {
				return err
			}
			v = snapshot()
		}
		return openPairing(v)
	case "enable":
		// Credential UI is the confirmation. Revalidate its target on submit.
		return change(op, index, name, v)
	case "update":
		title = "更新登录组件"
		detail = "更新期间登录服务会短暂停止，配对和加密记录将保留。"
		if !v.Patch {
			title = "启动登录服务"
			detail = "检查并启动登录服务，保留现有配对和加密记录。"
		}
	case "disable":
		title = "关闭指纹登录"
		detail = "将删除本机加密记录，保留手机配对。再次启用时需重新输入 Windows 密码。"
	case "uninstall":
		title = "卸载开机与解锁"
		detail = "将移除登录服务、专用防火墙规则、登录授权和加密记录。普通遥控不受影响。请在手机上另行移除登录记录。"
	default:
		return errors.New("未知操作")
	}
	if name != "" {
		detail += fmt.Sprintf("\n\n账户  %s\n网卡  %s\n\n仅在可信网络中继续。配对时对专用以太网的本机子网开放 TCP 39829。网卡唤醒不验证来源。", v.Account, name)
	}
	if err := approve(title, detail, v); err != nil {
		return err
	}
	if err := change(op, index, name, v); err != nil {
		return err
	}
	if op == "renew" || op == "upgrade" {
		return openPairing(snapshot())
	}
	return nil
}

func openPairing(v viewState) error {
	if v.Notice != "" {
		return errors.New(v.Notice)
	}
	if !taskAllowed("pair", v) {
		return errors.New("登录服务暂不可用，请检查服务状态")
	}
	if v.Paired && v.Rehearsed {
		return nil // Previous release or a biometric check finished after the window closed.
	}
	if !v.Paired && (v.Seconds <= 0 || len(v.QR) == 0) {
		return errors.New("无法获取配对码，请重新打开配对窗口")
	}
	publishPairing(v)
	// Closing the sheet is not a rollback (renew may already have revoked a
	// device). The page reads the actual state again when the task exits.
	return showPairing(v)
}
