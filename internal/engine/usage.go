package engine

import (
	"context"
	"os"
	"time"

	"idle-tamer-lives/internal/kick"
	"idle-tamer-lives/internal/twitch"
	"idle-tamer-lives/internal/winutil"
)

// UsageView is the footer: the computer's processor and memory, and the
// memory of the program and of each open game.
type UsageView struct {
	CPU       float64     `json:"cpu"`
	RAMUsedMB int         `json:"ramUsedMb"`
	RAMMB     int         `json:"ramMb"`
	ProgramMB int         `json:"programMb"`
	CardMB    map[int]int `json:"cardMb,omitempty"`
}

type usage struct {
	cpu  winutil.CPU
	view UsageView
}

// readUsage measures only while the window is open (nobody sees it otherwise).
func (e *Engine) readUsage(ctx context.Context) {
	e.mu.Lock()
	if !e.ui.Alive() {
		e.mu.Unlock()
		return
	}
	roots := []int{os.Getpid()}
	cards := map[int]int{}
	for id, c := range e.cards {
		if c.Alive() {
			cards[id] = c.cmd.Process.Pid
		}
	}
	e.mu.Unlock()

	cpu := winutil.ReadCPU()
	used, total := winutil.Memory()
	mem := winutil.TreeMemory(roots) // the program with every window it opened
	cardMem := winutil.TreeMemory(pids(cards))
	v := UsageView{
		RAMUsedMB: int(used >> 20), RAMMB: int(total >> 20),
		ProgramMB: int(mem[os.Getpid()] >> 20), CardMB: map[int]int{},
	}
	for id, pid := range cards {
		v.CardMB[id] = int(cardMem[pid] >> 20)
	}
	e.mu.Lock()
	v.CPU = cpu.Percent(e.use.cpu)
	e.use.cpu, e.use.view = cpu, v
	e.mu.Unlock()
}

func pids(m map[int]int) []int {
	out := make([]int, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	return out
}

// readAvatars looks up the pictures of the channels in the lists, a few at
// a time, with the accounts' own logins.
func (e *Engine) readAvatars(ctx context.Context) {
	cfg := e.st.Config()
	e.mu.Lock()
	var tw *twitch.Client
	var kc *kick.Client
	for _, id := range e.order {
		x := e.accts[id]
		if x == nil || x.status != "ok" {
			continue
		}
		if x.tw != nil && tw == nil {
			tw = x.tw
		}
		if x.kc != nil && kc == nil {
			kc = x.kc
		}
	}
	var twNeed, kickNeed []string
	now := time.Now()
	e.stats.mu.Lock()
	for _, c := range e.candidatesLocked(cfg, false) {
		key := c.Key()
		if e.stats.f.Avatars[key] != "" || now.Sub(e.stats.tried[key]) < 12*time.Hour {
			continue
		}
		if c.Platform == "twitch" && tw != nil && len(twNeed) < 100 {
			twNeed = append(twNeed, c.Login)
			e.stats.tried[key] = now
		} else if c.Platform == "kick" && kc != nil && len(kickNeed) < 10 {
			kickNeed = append(kickNeed, c.Login)
			e.stats.tried[key] = now
		}
	}
	e.stats.mu.Unlock()
	e.mu.Unlock()

	if tw != nil && len(twNeed) > 0 {
		c, cancel := context.WithTimeout(ctx, 20*time.Second)
		if m, err := tw.Avatars(c, twNeed); err == nil {
			e.stats.setAvatars("twitch", m)
		}
		cancel()
	}
	if kc != nil {
		for _, login := range kickNeed {
			c, cancel := context.WithTimeout(ctx, 20*time.Second)
			if ch, err := kc.Channel(c, login); err == nil && ch.Avatar != "" {
				e.stats.setAvatars("kick", map[string]string{login: ch.Avatar})
			}
			cancel()
			time.Sleep(2 * time.Second)
		}
	}
	if len(twNeed)+len(kickNeed) > 0 {
		e.changed()
	}
}
