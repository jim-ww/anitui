package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"
)

// playPromptModel asks which episode to play, pre-filled with the entry's
// current progress + 1, so a plain enter plays the next episode but any
// episode can be typed in instead (e.g. to rewatch one).
type playPromptModel struct {
	title string
	input input
}

func newPlayPromptModel(entry Anime) playPromptModel {
	suggested := 1
	if entry.Progress != nil {
		suggested = *entry.Progress + 1
	}
	return playPromptModel{title: entry.Title, input: newInput(strconv.Itoa(suggested))}
}

// playFinishedEvent reports the result of an ani-cli run in an external
// terminal, so progress can be recorded once it exits.
type playFinishedEvent struct {
	tcell.EventTime
	title string
	ep    int
	err   error
}

// stepEpisode adds delta to the episode input, clamped to at least 1, so
// left/right can nudge the suggested episode without retyping it.
func stepEpisode(in *input, delta int) {
	ep, err := strconv.Atoi(strings.TrimSpace(in.value()))
	if err != nil {
		return
	}
	in.set(strconv.Itoa(max(1, ep+delta)))
}

// handlePlayFinished records progress and today's watch date once ani-cli
// exits, moving a planned or paused entry to watching.
func (m *Model) handlePlayFinished(title string, ep int, err error) {
	if err != nil {
		m.err = fmt.Errorf("play: %w", err)
		return
	}
	entry, err := m.store.FindByTitle(title)
	if err != nil {
		m.err = fmt.Errorf("play: %w", err)
		return
	}
	entry.Progress = &ep
	entry = entry.RecordWatch(time.Now())
	if entry.Status == StatusPlanToWatch || entry.Status == StatusPaused {
		entry.Status = StatusWatching
	}
	if _, err := m.store.Update(entry.Title, entry); err != nil {
		m.err = fmt.Errorf("update progress: %w", err)
		return
	}
	m.refreshList()
	m.status = fmt.Sprintf("played episode %d of %s", ep, entry.Title)
}

// playInline hands the terminal over to ani-cli until it exits.
func (m *Model) playInline(title string, ep int) {
	cmd := playCommand(title, ep)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := m.scr.Suspend(); err != nil {
		m.err = fmt.Errorf("play: %w", err)
		return
	}
	err := cmd.Run()
	if rerr := m.scr.Resume(); rerr != nil && err == nil {
		err = rerr
	}
	m.handlePlayFinished(title, ep, err)
}

// playExternally runs ani-cli in a separate terminal window, leaving the TUI
// live in this one, and reports its exit status via playFinishedEvent once
// the window closes.
func (m *Model) playExternally(title string, ep int) {
	q := m.scr.EventQ()
	go func() {
		cmd, err := externalPlayCommand(title, ep)
		if err == nil {
			err = cmd.Run()
		}
		ev := &playFinishedEvent{title: title, ep: ep, err: err}
		ev.SetEventNow()
		q <- ev
	}()
}

func (m *Model) updatePlayPrompt(k string) {
	m.err = nil
	p := &m.play
	switch k {
	case "esc":
		m.mode = modeList
	case "left":
		stepEpisode(&p.input, -1)
	case "right":
		stepEpisode(&p.input, 1)
	case "enter":
		value := strings.TrimSpace(p.input.value())
		ep, err := strconv.Atoi(value)
		if err != nil || ep < 1 {
			m.err = fmt.Errorf("episode must be a whole number ≥ 1, not %q", value)
			return
		}
		entry, err := m.store.FindByTitle(p.title)
		m.mode = modeList
		if err != nil {
			m.err = fmt.Errorf("play: %w", err)
			return
		}
		if m.externalTerminal {
			m.status = fmt.Sprintf("playing episode %d of %s in external terminal...", ep, entry.Title)
			m.playExternally(entry.Title, ep)
			return
		}
		m.playInline(entry.Title, ep)
	default:
		p.input.handle(k)
	}
}

func (p playPromptModel) lines() []line {
	return []line{
		{{titleStyle, "Play " + p.title}},
		nil,
		append(line{{fieldLabelStyle, "episode: "}}, p.input.segs(tcell.StyleDefault, true)...),
		nil,
		{{helpStyle, "enter play  ←/→ episode  esc cancel"}},
	}
}
