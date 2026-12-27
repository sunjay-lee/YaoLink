// Package desktop owns the local API, device sessions and playback and transfer state.
package desktop

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"

	"yaolink.local/desktop/internal/platform"
)

const port = "39821"
const control = "127.0.0.1:" + port
const home = "http://" + control + "/"

type network struct {
	IP, Name string
	subnet   *net.IPNet
}
type device struct {
	Power, Session   bool
	App              bool
	Name             string
	IP, ID           string
	Files, Clipboard bool
}
type state struct {
	NativeWatch                                              bool
	WatchIndex, WatchTotal                                   int
	WatchCount                                               int
	WatchKnown                                               bool
	QueueRevision                                            uint64
	Standby                                                  bool
	ID                                                       string
	Title, Site, Media, PartTitle, Cover                     string
	Ready, ListCap, LibraryCap, FeedCap, ExploreCap, EndFull bool
	EndID, EndMedia, Notice                                  string

	Paused, Muted, Full, CanFull bool
	Time, Duration, Volume, Rate float64
}
type command struct {
	NativeWatch bool     `json:",omitempty"`
	WatchOID    string   `json:",omitempty"`
	Keys        []string `json:",omitempty"`
	Ticket      string   `json:",omitempty"`

	Mode      string `json:",omitempty"`
	Actor     string `json:",omitempty"`
	Revision  uint64 `json:",omitempty"`
	requested []string

	ModeVersion                      uint64      `json:"-"`
	Move                             *nativeMove `json:"-"`
	Position                         *int        `json:"-"` // set internally only, never from phone input
	ID, Action, Item, Source, Origin string
	Value                            float64
}
type answer struct {
	Error string
	Data  json.RawMessage
}
type pending struct {
	Automatic       bool
	ResultOnly      bool
	Cmd             command
	Key             string
	Reply           chan answer
	Until           time.Time
	Owner           string
	Triggered       bool
	Feature, Origin string
	Standby         bool
}
type agent struct {
	FastUntil time.Time
	Version   string
	Seen      time.Time
	Tabs      []state
	Queue     chan pending
	Waiting   map[string]pending
}
type hub struct {
	StartupPrompt    sync.Mutex
	ExtDir, ExtError string
	Power            shutdownJob
	ShutdownPC       func() error
	LockPC, SleepPC  func() error
	DisplayPC        func() bool
	DisplayAt        time.Time
	Countdown        func(*hub, string)
	AtLogin          bool
	Advert           interface{ Shutdown() }
	Home             profile
	Pair             pairing
	Browser          *http.Server
	NetNote          string
	sync.Mutex
	Exchange      exchange
	Stopping      bool
	Restart       bool
	Streams       int
	PendingBlocks map[string]time.Time
	Options       options
	Shelves       map[string]*shelf
	LAN           *http.Server
	Current       network
	Code          string
	webQR         string
	Expiry        time.Time
	Attempts      int
	Devices       map[string]device
	Agents        map[string]*agent
	Quit          chan struct{}
}

func newHub() *hub {
	return &hub{
		ShutdownPC: platform.ShutdownPC,
		LockPC:     platform.LockPC,
		SleepPC:    platform.SleepPC,
		DisplayPC:  platform.DisplayPC,
		Countdown:  countdownWindow,
		Options:    defaults(),
		Shelves:    map[string]*shelf{},
		Agents:     map[string]*agent{},
		Devices:    map[string]device{},
		Quit:       make(chan struct{}, 1),
	}
}

func token() string {
	var b [24]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
