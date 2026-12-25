package desktop

import (
	"slices"
	"time"
)

// Only the desktop chooses destinations. A phone can ask to step, never supply
// a URL or an arbitrary key to play. Keep history separate for each browser tab.
type queueMove struct {
	Plan      []videoItem
	Owner     string
	Automatic bool
	Watch     bool
	From, To  videoItem
	Button    bool
	Until     time.Time
}

func (s *shelf) busy() bool {
	if s.InFlight != nil && time.Now().After(s.InFlight.Until) {
		s.InFlight = nil
	}
	return s.InFlight != nil || (s.Follow != nil && time.Now().Before(s.Follow.Until))
}

// Items always contains the complete temporary list. Now identifies the
// current row by key, even after a reorder. If the user removes that row,
// Gap points between the surviving neighbours until the next transition.
func (s *shelf) resetCursor() {
	s.Home, s.Now = videoItem{}, videoItem{}
	s.Gap = 0
	s.InFlight = nil
	s.Revision++
}

func (s *shelf) index(key string) int {
	if key == "" {
		return -1
	}
	return slices.IndexFunc(s.Items, func(v videoItem) bool { return v.Key == key })
}

func (s *shelf) nextIndex() int {
	if s.Now.Key == "" {
		return 0
	}
	if i := s.index(s.Now.Key); i >= 0 {
		return i + 1
	}
	return min(s.Gap, len(s.Items))
}

func (s *shelf) previousItem() (videoItem, bool) {
	if s.Now.Key == "" {
		return videoItem{}, false
	}
	i := s.index(s.Now.Key)
	if i < 0 {
		i = s.nextIndex()
	}
	if i > 0 {
		return s.Items[i-1], true
	}
	if s.Home.Key != "" && s.Home.Key != s.Now.Key && s.index(s.Home.Key) < 0 {
		return s.Home, true
	}
	return videoItem{}, false
}

// Removing a row must neither stop the video nor bring it back on "previous".
func (s *shelf) removeRows(drop func(videoItem) bool) {
	pos := s.nextIndex()
	kept := s.Items[:0]
	s.Gap = 0
	for i, row := range s.Items {
		if drop(row) {
			if row.Key == s.Home.Key {
				s.Home = videoItem{}
			}
			continue
		}
		if i < pos {
			s.Gap++
		}
		kept = append(kept, row)
	}
	clear(s.Items[len(kept):])
	s.Items = kept
	if len(kept) == 0 && s.Now.Key != "" {
		s.resetCursor()
	}
}

func (s *shelf) pruneHistory(keep func(videoItem) bool) {
	s.removeRows(func(i videoItem) bool { return !keep(i) })
	if s.Now.Key != "" && !keep(s.Now) {
		s.resetCursor()
	}
	if s.Home.Key != "" && !keep(s.Home) {
		s.Home = videoItem{}
	}
	if m := s.InFlight; m != nil && (!keep(m.To) || m.From.Key != "" && !keep(m.From)) {
		s.InFlight = nil
	}
	s.Revision++
}

// Mark a row only on actual playback (or a very short video's ended event).
// A ready but blocked player and skipped rows do not count as history.
func (s *shelf) markPlaying(st state) {
	if s.Now.Key == "" || s.Now.Played != 0 || s.Now.Key != st.Media || !st.Ready ||
		s.accountPlaying() || st.Paused && (st.EndID == "" || st.EndMedia != st.Media || st.EndID == s.End) {
		return
	}
	if i := s.index(st.Media); i >= 0 {
		s.Revision++
		s.Now.Played = s.Revision
		s.Items[i].Played = s.Revision
		s.Items[i].Progress = 0 // Do not reapply an old History seek when replaying.
	}
}

func (s *shelf) prepareJump(st state, owner string, to videoItem, button bool, f options) command {
	before := s.Now
	if before.Key != st.Media {
		before = videoItem{}
		// Including the original video lets the first Back go home, even if the
		// user started the video on the PC before adding anything on the phone.
		if mediaKey.MatchString(st.Media) {
			before = videoItem{Key: st.Media, Title: st.Title, Origin: "queue", owner: owner}
			if st.PartTitle != "" {
				before.Title = st.PartTitle
			}
			if before.Title == "" {
				before.Title = st.Media
			}
		}
	}
	before.Progress = 0
	m := &queueMove{From: before, To: to, Button: button, Until: time.Now().Add(9 * time.Second)}
	m.Watch = s.accountPlaying()
	m.Owner = owner
	s.InFlight = m
	cmd := command{Action: "jump", Move: m, Item: to.Key, Source: st.Media, Position: f.position(to)}
	if to.Group != "" {
		cmd.Origin = "series"
	}
	if st.Full || (!button && st.EndFull && st.EndMedia == st.Media) {
		cmd.Value = 1
	}
	return cmd
}

func (s *shelf) finishMove(m *queueMove) {
	s.PauseQueue = false
	if m.Watch && s.Watch != nil {
		s.Home, s.Now = videoItem{}, videoItem{}
		s.Gap = 0
		s.Watch.accept(m)
		if m.Owner != "" && m.Owner != s.Watch.Owner && !m.Automatic {
			s.Watch.Owner = m.Owner
			for i := range s.Watch.Rows {
				s.Watch.Rows[i].owner = m.Owner
			}
		}
		s.Revision++
		return
	}
	if q := s.Watch; q != nil && q.Started {
		q.Started = false
		q.Insert = videoItem{}
		q.Interlude = ""
		q.Anchor = ""
	}
	if m.Plan != nil {
		s.Items = m.Plan
	}
	// Preserve the original PC video as the single step before the first row.
	// It is not a queue entry and must never be published as a played row.
	if s.Now.Key == "" {
		s.Home = videoItem{}
		if (m.Button || m.Automatic) && m.From.Key != "" && m.From.Key != m.To.Key && s.index(m.From.Key) < 0 {
			s.Home = m.From
		}
	}
	s.Now = m.To
	s.Now.Played = 0
	s.Gap = 0
	s.Revision++
}

func (s *shelf) nextItem(media string) (videoItem, bool) {
	if s.accountPlaying() {
		return s.Watch.step(media, false)
	}
	for _, i := range s.Items[s.nextIndex():] {
		if i.Key != media {
			return i, true
		}
	}
	return videoItem{}, false
}

// Empty, untouched queues keep native episode/part navigation. Once playing a
// queue, never jump to an unrelated Bilibili recommendation at its boundaries.
func (s *shelf) step(st state, owner string, c *command, f options) (bool, string) {
	if !f.allowed("queue") || !st.LibraryCap || st.Site != "哔哩哔哩" {
		return false, ""
	}
	if s.busy() {
		return false, "正在切换视频，请稍候"
	}
	if s.PauseQueue && !s.accountPlaying() {
		return false, ""
	}
	prev := c.Action == "prev"
	var target videoItem
	if s.accountPlaying() {
		var ok bool
		target, ok = s.Watch.step(st.Media, prev)
		if !ok {
			if prev {
				return false, "已到稍后再看开头"
			}
			return false, "已到稍后再看末尾"
		}
	} else if prev {
		var ok bool
		target, ok = s.previousItem()
		if !ok {
			if s.Now.Key != "" || len(s.Items) > 0 {
				return false, "已到队列开头"
			}
			return false, ""
		}
	} else {
		var ok bool
		target, ok = s.nextItem(st.Media)
		if !ok {
			if s.Now.Key != "" || len(s.Items) > 0 {
				return false, "已到队列末尾，可继续添加视频"
			}
			return false, ""
		}
	}
	id := c.ID
	*c = s.prepareJump(st, owner, target, true, f)
	c.ID = id
	return true, ""
}
