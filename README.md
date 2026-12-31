# anitui

![screenshot](.github/assets/screenshot.png)

A terminal anime watch-list. Flat CSV storage, single static binary, no server.

## Features

- Status tabs with counts, fuzzy search, and sorting (added, last watch, started, completed, rating, title)
- One-key episode tracking (`+`), with a details pane showing watch history and the next expected episode of airing shows
- Status changes, deletion, and updates all support undo
- Play an episode straight from the list via `ani-cli`, with episode number suggested from progress
- Stats view: totals per status, approximate time watched, top-rated favorites

## Installation

### Go install

    go install github.com/jim-ww/anitui/v2@latest

### Run with Nix

    nix run github:jim-ww/anitui

or add it to your profile / flake inputs and run `anitui` directly:

```nix
{
  inputs.anitui.url = "github:jim-ww/anitui";
  # then reference inputs.anitui.packages.${system}.default
}
```

### Build from source

```
git clone git@github.com:jim-ww/anitui.git
cd anitui
go build -o anitui .
```

## Run

```
./anitui -dataPath ~/anime.csv
```

`-dataPath` defaults to `$XDG_DATA_HOME/anitui/anime.csv` (or the OS equivalent).
Several instances can share a data file: writes take turns using a lock file (`<path>.lock`), and each instance picks up the changes of the others. If two change the same entry at once, the last save wins.

Playing an episode (`p`) shells out to [`ani-cli`](https://github.com/pystardust/ani-cli), which must be on `$PATH`.

## Keys

| Key | Action |
|---|---|
| `j`/`k`, `↑`/`↓` | move |
| `g`/`G` | top/bottom |
| `ctrl+d`/`ctrl+u` | half page down/up |
| `ctrl+f`/`ctrl+b` | page down/up |
| `h`/`l`, `←`/`→`, `tab` | previous/next status tab |
| `1`–`7` | jump to status tab |
| `/` | fuzzy search title and notes (prefix a word with `'` for an exact match); `esc` clears |
| `+` | mark the next episode watched today (planned/paused entries move to watching) |
| `-` | step progress back one episode |
| `p` | play an episode with `ani-cli` (suggests the next one), then asks which episode you got to and records it with today's date |
| `space` | set status |
| `a` | add entry |
| `enter`, `e` | edit entry |
| `d` | delete entry (confirm) |
| `u` | undo last change |
| `s` | sort (added, last watch, started, completed, rating, title) |
| `v` | toggle watch-history columns |
| `r` | hide airing shows whose next episode probably isn't out yet |
| `i` | toggle the details pane (details popup on narrow terminals) |
| `t` | stats |
| `?` | help |
| `q` | quit |

In the edit form: `tab`/`↑`/`↓` move between fields, `enter` goes to the next field (and saves on the last one), `ctrl+s` saves, `ctrl+t` adds today to the watch dates, `esc` cancels.

The mouse works too: click a row to select it, click a tab to switch, scroll to move.

## Data

Entries are stored in a single CSV file. Writes are atomic and the previous version is copied to `<path>.bak` before each write, so a crash mid-write can't corrupt or lose data.

## Support

**Monero (XMR)**
```
83YGRqP8uHed6NeegZQeX9ccCxbzoRHHEEi7pTwk4aqdJZEVXXA6NWtetnsEM2v33zFBBt3Rp6DNhU9qhJEGPspU14yN8t7
```

## License

[GPLv3](LICENSE). Free to use, study, share, and modify — provided you keep the same freedoms for others.
