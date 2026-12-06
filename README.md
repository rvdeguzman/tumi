# tumi

tumi is a calculator notepad for the terminal, modeled on [Numi](https://numi.app). You type on the left, and tumi shows each line's result on the right as you type.

## What it calculates

- Units convert into each other, for example `5 km in miles` or `20 °C + 5 K`.
- Currencies and crypto use live rates, which tumi caches on disk, for example `$30 + 20 EUR in GBP`.
- Dates, times and timezones work in arithmetic, for example `now in Tokyo`, `3pm PST` or `Jan 31 + 1 month`.
- Percentages read as words, for example `20% off $80` or `5% of 300`.
- Vectors support entrywise functions and statistics, for example `exp([1 2 3])`, `mean([1 2 3])` or `softmax([1 2 3])`.
- Documents can use variables, labels, `prev`, `sum` and `avg`, functions, and trig with a degree or radian mode.
- Numbers can show in hex, binary or color form, for example `255 in hex` or `#FF8800`.

The editor has syntax highlighting, undo, clipboard copy, autosave and optional vim keys.

## Install

tumi needs Go 1.27 or later.

```sh
make install          # installs tumi to ~/.local/bin
make install VIM=1    # installs tumi with vim keys on by default
make build            # builds ./tumi
make test             # runs go vet and go test
```

## Usage

```sh
tumi                  # opens the scratch document
tumi notes.tumi       # opens or creates a .tumi, .numi or .txt file
tumi --demo           # opens a throwaway tour of every feature
tumi --vim notes.tumi # edits with vim keys
tumi 5 km in miles    # prints 3.10685596 mi
tumi -e 'rent = $1200\nrent * 12'
cat sheet.txt | tumi  # prints one result per input line
```

Press F1 in the editor to open the cheat sheet.

### Environment

| Variable    | Effect |
|-------------|--------|
| `TUMI_FILE` | Sets the scratch document path. The default is `<user config dir>/tumi/scratch.tumi`. |
| `TUMI_VIM`  | `1` turns vim keys on, and `0` turns them off. |

## Code layout

- `cmd/tumi` holds the command-line entry point.
- `internal/calc` lexes, parses and evaluates each line.
- `internal/rates` fetches fiat and crypto rates and caches them.
- `internal/tui` is the full-screen editor, built on Bubble Tea.
