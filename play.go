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
// terminal, so progress can be asked for once it exits.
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

// episode parses the entered episode number.
func (p playPromptModel) episode() (int, error) {
	value := strings.TrimSpace(p.input.value())
	ep, err := strconv.Atoi(value)
	if err != nil || ep < 1 {
		return 0, fmt.Errorf("episode must be a whole number ≥ 1, not %q", value)
	}
	return ep, nil
}

// edit applies a key to the episode input.
func (p *playPromptModel) edit(k string) {
	switch k {
	case "left":
		stepEpisode(&p.input, -1)
	case "right":
		stepEpisode(&p.input, 1)
	default:
		p.input.handle(k)
	}
}

// recordEpisode marks episode ep of title as watched today, moving a
// planned or paused entry to watching. Going back to an earlier episode
// keeps the progress already made, except on a rewatch.
func (m *Model) recordEpisode(title string, ep int) error {
	entry, err := m.store.FindByTitle(title)
	if err != nil {
		return err
	}
	rewatch := entry.Status == StatusCompleted || entry.Status == StatusRewatching
	if rewatch || entry.Progress == nil || ep > *entry.Progress {
		entry.Progress = &ep
	}
	entry = entry.RecordWatch(time.Now())
	if entry.Status == StatusPlanToWatch || entry.Status == StatusPaused {
		entry.Status = StatusWatching
	}
	if _, err := m.store.Update(entry.Title, entry); err != nil {
		return err
	}
	m.refreshList()
	return nil
}

// handlePlayFinished queues a prompt for the last episode watched once
// ani-cli exits: its exit status doesn't tell whether the episode was really
// watched, or whether others were played from its menu.
func (m *Model) handlePlayFinished(title string, ep int, err error) {
	if err != nil {
		m.err = fmt.Errorf("play: %w", err)
		return
	}
	m.finished = append(m.finished, playPromptModel{title: title, input: newInput(strconv.Itoa(ep))})
	m.promptWatched()
}

// promptWatched opens the next queued watched prompt, unless the user is in
// the middle of something else.
func (m *Model) promptWatched() {
	if m.mode != modeList || m.list.searching || len(m.finished) == 0 {
		return
	}
	m.watchedPrompt, m.finished = m.finished[0], m.finished[1:]
	m.mode = modeWatchedPrompt
}

func (m *Model) updateWatchedPrompt(k string) {
	m.err = nil
	p := &m.watchedPrompt
	switch k {
	case "esc":
		m.mode = modeList
	case "enter":
		ep, err := p.episode()
		if err != nil {
			m.err = err
			return
		}
		m.mode = modeList
		if err := m.recordEpisode(p.title, ep); err != nil {
			m.err = fmt.Errorf("play: %w", err)
			return
		}
		m.status = fmt.Sprintf("watched episode %d of %s · u to undo", ep, p.title)
	default:
		p.edit(k)
	}
}

// watched marks the next episode of a as watched today, without playing it.
func (m *Model) watched(a Anime) {
	ep := 1
	if a.Progress != nil {
		ep = *a.Progress + 1
	}
	if err := m.recordEpisode(a.Title, ep); err != nil {
		m.err = err
		return
	}
	m.status = fmt.Sprintf("%s: episode %d watched · u to undo", a.Title, ep)
}

// unwatched steps a's progress back one episode, leaving watch dates alone.
func (m *Model) unwatched(a Anime) {
	if a.Progress == nil || *a.Progress == 0 {
		return
	}
	ep := *a.Progress - 1
	a.Progress = &ep
	if _, err := m.store.Update(a.Title, a); err != nil {
		m.err = err
		return
	}
	m.refreshList()
	m.status = fmt.Sprintf("%s: back to episode %d", a.Title, ep)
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
	m.refresh() // the event loop was blocked while playing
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
	case "enter":
		ep, err := p.episode()
		if err != nil {
			m.err = err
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
		p.edit(k)
	}
}

// lines renders the prompt, with labels for its enter and esc actions.
func (p playPromptModel) lines(enter, esc string) []line {
	ep := p.input.segs(tcell.StyleDefault.Bold(true), true, 0)
	return []line{
		{{titleStyle, p.title}},
		nil,
		append(append(line{{labelStyle, "episode  "}, {dimStyle, "‹ "}}, ep...), seg{dimStyle, " ›"}),
		nil,
		hints("enter", enter, "←/→", "episode", "esc", esc),
	}
}
