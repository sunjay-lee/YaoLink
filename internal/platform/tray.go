// Package platform implements native desktop integration. Linux is a test host only.
package platform

// Tray exposes only the operations needed by the native menu.
// The desktop service owns the state and serializes all changes.
type Tray struct {
	HomeURL string
	Quit    <-chan struct{}
	Inbox   func() (string, error)
	Stop    func(restart bool) error
}
