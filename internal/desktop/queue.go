package desktop

import (
	"slices"
	"time"
)

// Only the desktop chooses destinations. A phone can ask to step, never supply
// a URL or an arbitrary key to play. Keep history separate for each browser tab.
type queueMove struct {
	Plan         []videoItem
	Owner        string
	Automatic    bool
	Watch        bool
	From, To     videoItem
	Prev, Button bool
	Until        time.Time
}

func (s *shelf) busy() bool {
	if s.InFlight != nil && time.Now().After(s.InFlight.Until) {
		s.InFlight = nil
	}
	return s.InFlight != nil || (s.Follow != nil && time.Now().Before(s.Follow.Until))
}

func (s *shelf) resetHistory() {
	s.Previous = nil
	s.Now = videoItem{}
	s.InFlight = nil
	s.Revision++
}

func (s *shelf) pruneHistory(keep func(videoItem) bool) {
	if s.Now.Key != "" && !keep(s.Now) {
		s.resetHistory()
	}
	if m := s.InFlight; m != nil && (!keep(m.To) || m.From.Key != "" && !keep(m.From)) {
		s.InFlight = nil
	}
	s.Previous = slices.DeleteFunc(s.Previous, func(i videoItem) bool { return !keep(i) })
	s.Revision++
}

func (s *shelf) prepareJump(st state, owner string, to videoItem, prev, button bool, f options) command {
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
	m := &queueMove{From: before, To: to, Prev: prev, Button: button, Until: time.Now().Add(9 * time.Second)}
	m.Watch = s.accountPlaying()
	m.Owner = owner
	s.InFlight = m
	cmd := command{Action: "jump", Move: m, Item: to.Key, Source: st.Media, Position: f.position(to)}
	if to.Group != "" {
		cmd.Origin = "series"
	}
	if st.Full || (!button && st.EndFull) {
		cmd.Value = 1
	}
	return cmd
}

func (s *shelf) finishMove(m *queueMove) {
	s.PauseQueue = false
	if m.Watch && s.Watch != nil {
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
		if m.From.Key != "" && m.From.Key != m.To.Key {
			s.Previous = append(s.Previous, m.From)
		}
		if len(s.Previous) > maxQueue {
			s.Previous = s.Previous[len(s.Previous)-maxQueue:]
		}
		s.Now = m.To
		s.Revision++
		return
	}
	// On a direct tap, start at the chosen row. Keep earlier rows reachable
	// via Previous, without scheduling them before the following row.
	if !m.Prev && !m.Button {
		for i, item := range s.Items {
			if item.Key == m.To.Key {
				if i > 0 {
					if m.From.Key != "" && m.From.Key != m.To.Key {
						s.Previous = append(s.Previous, m.From)
					}
					for _, prior := range s.Items[:i] {
						if prior.Key != m.From.Key {
							s.Previous = append(s.Previous, prior)
						}
					}
					if len(s.Previous) > maxQueue {
						s.Previous = s.Previous[len(s.Previous)-maxQueue:]
					}
					s.Items = s.Items[i:]
					m.From = videoItem{}
				}
				break
			}
		}
	}
	s.Items = slices.DeleteFunc(s.Items, func(i videoItem) bool { return i.Key == m.To.Key || i.Key == m.From.Key })
	if m.Prev {
		if len(s.Previous) > 0 {
			s.Previous = s.Previous[:len(s.Previous)-1]
		}
		if m.From.Key != "" && m.From.Key != m.To.Key {
			s.Items = append([]videoItem{m.From}, s.Items...)
		}
	} else if m.From.Key != "" && m.From.Key != m.To.Key {
		s.Previous = append(s.Previous, m.From)
		if len(s.Previous) > maxQueue {
			s.Previous = s.Previous[len(s.Previous)-maxQueue:]
		}
	}
	s.Now = m.To
	s.Revision++
}

func (s *shelf) nextItem(media string) (videoItem, bool) {
	if s.accountPlaying() {
		return s.Watch.step(media, false)
	}
	for _, i := range s.Items {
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
		if len(s.Previous) == 0 {
			if s.Now.Key != "" || len(s.Items) > 0 {
				return false, "已到队列开头"
			}
			return false, ""
		}
		if len(s.Items) >= maxQueue {
			return false, "队列已满，请先移除一条再返回"
		}
		target = s.Previous[len(s.Previous)-1]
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
	*c = s.prepareJump(st, owner, target, prev, true, f)
	c.ID = id
	return true, ""
}
