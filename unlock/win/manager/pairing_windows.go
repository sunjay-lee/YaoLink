package manager

import (
	"errors"
	"time"

	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc/mgr"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/system"
)

// One display-only value on the existing SCM service key. Do not create a key
// or a subkey. It disappears with the service, including during rollback.
const serviceKey = `SYSTEM\CurrentControlSet\Services\` + system.Name
const pairingValue = "YaoLinkPairing"

func PairingDisplay(enabled bool) string {
	return publicPairing(enabled, system.RegString(serviceKey, pairingValue))
}

// Best effort only. Never make removal of a credential or service depend on
// the hint being writable. snapshot checks ownership and the SCM image path.
func publishPairing(v viewState) {
	if !v.serviceOwned {
		return
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, serviceKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if k.SetStringValue(pairingValue, publicPairing(false, v.stage)) != nil {
		_ = k.DeleteValue(pairingValue)
	}
}

func issueInvitation(s *mgr.Service, dir string, before bridge.Config) (err error) {
	if err = verifyInstalled(dir); err != nil {
		return err
	}
	if err = validateUpgrade(s, dir, before, true); err != nil {
		return err
	}
	if err = freeKeys(); err != nil {
		return err
	}
	if pairingStage(before) != "unpaired" || time.Now().Unix() < before.Expires {
		return errors.New("配对状态已变化，请重新查看")
	}
	if err = stop(s); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, start(s)) }()
	stopped, err := system.Load(dir)
	if err != nil {
		return err
	}
	next, err := refreshInvitation(before, stopped, time.Now())
	if err != nil {
		return err
	}
	if err = freeKeys(); err != nil {
		return err
	}
	return system.Save(dir, next)
}
