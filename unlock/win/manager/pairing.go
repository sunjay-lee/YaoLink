package manager

import (
	"crypto/rand"
	"errors"
	"reflect"
	"time"

	"yaolink.local/unlock/internal/bridge"
)

// Treat partial or foreign records as unknown. An incomplete phone record
// must never be overwritten by asking to see a QR code.
func pairingStage(c bridge.Config) string {
	if c.Version != configVersion {
		return "unknown"
	}
	if c.Paired() {
		if c.Rehearsed {
			return "paired"
		}
		return "pending"
	}
	if c.PhoneIP == "" && len(c.PhoneKey) == 0 && c.StatusKey == [32]byte{} && !c.Rehearsed && c.Pair != [32]byte{} {
		return "unpaired"
	}
	return "unknown"
}

// Display metadata is never an authorization source. Ignore unknown data in
// older installs, and never forward arbitrary registry strings to the page.
func publicPairing(enabled bool, hint string) string {
	if enabled {
		return "paired"
	}
	switch hint {
	case "paired", "pending", "unpaired":
		return hint
	}
	return "unknown"
}

// Compare the records on both sides of stopping the service. An invitation
// changes only its single-use secret and expiration, never the PC identity.
func refreshInvitation(before, stopped bridge.Config, now time.Time) (bridge.Config, error) {
	if !reflect.DeepEqual(before, stopped) || pairingStage(stopped) != "unpaired" || now.Unix() < stopped.Expires {
		return bridge.Config{}, errors.New("配对状态已变化，请重新查看")
	}
	rand.Read(stopped.Pair[:])
	stopped.Expires = now.Add(5 * time.Minute).Unix()
	return stopped, nil
}

// Stop drawing the QR as soon as a phone binds. Once the service has
// consumed the one-use invitation, allow time for the phone prompt even
// when the scan happened near the end of the invitation lifetime.
func pairingWindowClosed(current, next viewState, timeout bool) bool {
	if next.Pin != current.Pin || next.Account != current.Account || next.Rehearsed ||
		!next.Running || next.Unknown || next.Notice != "" || next.Enabled {
		return true
	}
	if current.Paired && (!next.Paired || current.PhoneCode != next.PhoneCode || current.PhoneIP != next.PhoneIP) {
		return true
	}
	return timeout || (!next.Paired && (next.Seconds <= 0 || len(next.QR) == 0))
}
