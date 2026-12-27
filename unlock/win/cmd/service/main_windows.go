package main

import (
	"crypto/tls"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/system"
)

type handler struct{}

func main() {
	if err := svc.Run(system.Name, handler{}); err != nil {
		os.Exit(1)
	}
}

func (handler) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending, WaitHint: 6000}
	dir, err := system.Root()
	if err != nil {
		return true, 101
	}
	cfg, err := system.Load(dir)
	if err != nil || cfg.Version != 3 || !cfg.Allows(cfg.IP) || cfg.PhoneIP == cfg.IP || (!cfg.Paired() && (cfg.Pair == [32]byte{} || cfg.Rehearsed || cfg.PhoneIP != "")) {
		return true, 102
	}
	if system.Local(cfg) != nil {
		return true, 103
	}
	options, err := cfg.TLS()
	if err != nil {
		return true, 104
	}
	enabled := system.Enabled(dir, cfg)
	b := bridge.New(cfg, enabled, func(c bridge.Config) error { return system.Save(dir, c) })
	b.DesktopActive = func() bool { return consoleMatches(windows.WTSGetActiveConsoleSessionId(), cfg, true) }
	if enabled {
		b.Granted = func() {
			requestDisplay()
			key, e := registry.OpenKey(registry.LOCAL_MACHINE, system.Settings, registry.SET_VALUE)
			if e == nil {
				defer key.Close()
				_ = key.SetStringValue("LastApproval", time.Now().Format("01-02 15:04:05"))
			}
		}
		b.Wrapped = func() ([256]byte, error) {
			if !checkConsole(windows.WTSGetActiveConsoleSessionId(), cfg) {
				return [256]byte{}, errors.New("会话已切换")
			}
			return system.CredentialChallenge(dir, cfg)
		}
		b.LoadLocal = func(wrapped [256]byte, part []byte) ([]byte, error) {
			if !checkConsole(windows.WTSGetActiveConsoleSessionId(), cfg) {
				return nil, errors.New("会话已切换")
			}
			return system.LoadCredential(dir, cfg, wrapped, part)
		}
	}
	defer b.Invalidate()
	// The service may start before DHCP. Bind only the selected address and retry
	// while the interface is absent. Never fall back to a wildcard listener.
	quit := make(chan struct{})
	defer close(quit)
	if enabled {
		h, e := newPipe()
		if e != nil {
			return true, 105
		}
		go pipeLoop(h, b, cfg, dir)
	}
	ln, e := net.Listen("tcp4", net.JoinHostPort(cfg.IP, bridge.Port))
	if e != nil && !errors.Is(e, windows.WSAEADDRNOTAVAIL) {
		return true, 106
	}
	go listen(ln, options, cfg, b, quit)
	state := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptSessionChange | svc.AcceptPowerEvent}
	changes <- state
	timer := time.NewTicker(250 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			b.Tick()
		case req := <-requests:
			switch req.Cmd {
			case svc.Interrogate:
				changes <- state
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				return false, 0
			case svc.SessionChange:
				b.Invalidate()
			case svc.PowerEvent:
				powerEvent(b, req.EventType)
			}
		}
	}
}
func listen(ln net.Listener, options *tls.Config, c bridge.Config, b *bridge.Broker, quit <-chan struct{}) {
	slots := make(chan struct{}, 8)
	for {
		if ln == nil {
			select {
			case <-quit:
				return
			case <-time.After(3 * time.Second):
			}
			ln, _ = net.Listen("tcp4", net.JoinHostPort(c.IP, bridge.Port))
			continue
		}
		client, err := ln.Accept()
		if err != nil {
			ln.Close()
			ln = nil
			continue
		}
		addr, _, err := net.SplitHostPort(client.RemoteAddr().String())
		if err != nil || !c.Allows(addr) {
			client.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			go func(conn net.Conn, remote string) {
				defer func() { <-slots }()
				valid := func() bool {
					host, port, e := net.SplitHostPort(conn.LocalAddr().String())
					return e == nil && host == c.IP && port == bridge.Port && c.Allows(remote) && (c.PhoneIP == "" || remote == c.PhoneIP) && selectedNetwork(c, remote)
				}
				b.Serve(tls.Server(conn, options), remote, valid)
			}(client, addr)
		default:
			client.Close()
		}
	}
}
func newPipe() (windows.Handle, error) {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)")
	if err != nil {
		return 0, err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	return windows.CreateNamedPipe(system.Ptr("\\\\.\\pipe\\YaoLinkUnlock.v1"), windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 1024, 128, 200, &sa)
}

// The local peer must be the system LogonUI process attached to this console.
// A different local process, remote session, or a recycled PID cannot claim a grant.
func identify(pipe windows.Handle) (p bridge.Peer, ok bool) {
	if windows.GetNamedPipeClientProcessId(pipe, &p.PID) != nil || p.PID == 0 {
		return p, false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.PID)
	if err != nil {
		return p, false
	}
	defer windows.CloseHandle(h)
	if windows.ProcessIdToSessionId(p.PID, &p.Session) != nil || p.Session == 0 || p.Session != windows.WTSGetActiveConsoleSessionId() {
		return p, false
	}
	var start, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &start, &exit, &kernel, &user) != nil {
		return p, false
	}
	p.Started = uint64(start.HighDateTime)<<32 | uint64(start.LowDateTime)
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return p, false
	}
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil || !strings.EqualFold(windows.UTF16ToString(buf), filepath.Join(sys, "LogonUI.exe")) {
		return p, false
	}
	sid, err := system.ProcessUser(h)
	if err != nil || !sid.IsWellKnown(windows.WinLocalSystemSid) {
		return p, false
	}
	return p, true
}
func pipeLoop(h windows.Handle, b *bridge.Broker, c bridge.Config, dir string) {
	defer windows.CloseHandle(h)
	for {
		if err := windows.ConnectNamedPipe(h, nil); err != nil && err != windows.ERROR_PIPE_CONNECTED {
			windows.DisconnectNamedPipe(h)
			time.Sleep(80 * time.Millisecond)
			continue
		}
		handlePipe(h, b, c, dir)
		windows.DisconnectNamedPipe(h)
	}
}
func handlePipe(h windows.Handle, b *bridge.Broker, c bridge.Config, dir string) {
	p, ok := identify(h)
	if !ok {
		return
	}
	var req [17]byte
	var n uint32
	for pos := 0; pos < len(req); {
		if err := windows.ReadFile(h, req[pos:], &n, nil); err != nil || n == 0 {
			return
		}
		pos += int(n)
	}
	if p.Session != windows.WTSGetActiveConsoleSessionId() || !system.Enabled(dir, c) || !checkConsole(p.Session, c) {
		b.Invalidate()
		return
	}
	if req[0] == 2 && system.Local(c) != nil {
		b.Invalidate()
		return
	}
	reply := b.Pipe(p, req)
	defer clear(reply)
	if windows.WriteFile(h, reply, &n, nil) == nil {
		windows.FlushFileBuffers(h)
	}
}
