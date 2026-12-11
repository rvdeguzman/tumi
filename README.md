# tumi

tumi is a calculator notepad for the terminal, modeled on [Numi](https://numi.app). You type on the left, and tumi shows each line's result on the right as you type.

![tumi demo](docs/demo.gif)

## What it calculates

- Units convert into each other, for example `5 km in miles` or `20 °C + 5 K`.
- Currencies and crypto use live rates, which tumi caches on disk, for example `$30 + 20 EUR in GBP`.
- Dates, times and timezones work in arithmetic, for example `now in Tokyo`, `3pm PST` or `Jan 31 + 1 month`.
- Percentages read as words, for example `20% off $80` or `5% of 300`.
- Vectors support entrywise functions and statistics, for example `exp([1 2 3])`, `mean([1 2 3])` or `softmax([1 2 3])`.
- Matrices and calculus work in place, for example `det([2 1; 1 3])`, `solve(A, [3; 5])`, `eig(A)`, `rref(A)`, and `ddx(f(x), 2)` after defining `f(x) = x^3 - 2x`. Matrix results draw as grids.
- Documents can use variables, labels, `prev`, `sum` and `avg`, functions, and trig with a degree or radian mode.
- Numbers can show in hex, binary or color form, for example `255 in hex` or `#FF8800`.

The editor has syntax highlighting, undo, clipboard copy, autosave, optional vim keys, and a settings drawer (F2) whose changes apply as you make them: themes, a frame, dotted leaders, line numbers and number formatting.

Here it works through a problem set next to the assignment in tmux:

![tumi solving a linear algebra and calculus problem set in tmux](docs/math.gif)

## Install

tumi needs Go 1.27 or later.

```sh
make install          # installs tumi to ~/.local/bin
make install VIM=1    # installs tumi with vim keys on by default
make build            # builds ./tumi
make test             # runs go vet and go test
make demo             # re-records docs/demo.gif and docs/math.gif (needs asciinema, agg, tmux)
```

## Usage

```sh
tumi                  # opens the scratch document (or the last file, or a blank page; see Settings)
tumi notes.tumi       # opens or creates a .tumi, .numi or .txt file
tumi --demo           # opens a throwaway tour of every feature
tumi --vim notes.tumi # edits with vim keys
tumi 5 km in miles    # prints 3.10685596 mi
tumi -e 'rent = $1200\nrent * 12'
cat sheet.txt | tumi  # prints one result per input line
```

Press F1 in the editor to open the cheat sheet.

### Settings

Press F2 (or ctrl+o, or `:settings` with vim keys) to open the settings drawer on the right. Move with ↑↓ or j/k and change a value with space, enter or ←→. Each change applies at once and is saved; esc or F2 closes the drawer.

| Group | Setting | Values |
|---|---|---|
| Editor | On launch | `scratch` (default), `last file`, or `blank`, a fresh document deleted on exit |
| Editor | Vim keys | off (default) or on |
| Editor | Line numbers | off (default) or on |
| Math | Angle | `deg` (default) or `rad`, for trig on plain numbers; a `deg` or `rad` line still switches |
| Math | Decimals | `auto` (default), or 0, 2 or 4 fixed places |
| Math | Thousands separators | on (default) or off |
| Appearance | Theme | `auto` (default; follows the terminal background), `midnight`, `paper`, `nord`, `catppuccin` |
| Appearance | Frame | `none` (default) or `rounded`, a border with the file name and rates |
| Appearance | Leaders | off (default) or on, dotted leaders from each line to its result |

Settings live in `<user config dir>/tumi/config.json`, or in `$TUMI_CONFIG`. The math settings also apply to `tumi EXPR`, `tumi -e` and piped input. `--vim`, `--no-vim` and `TUMI_VIM` override the saved vim keys setting for one run without changing it. A build with `VIM=1` starts with vim keys on; once the settings file exists, the saved setting wins.

### Environment

| Variable      | Effect |
|---------------|--------|
| `TUMI_FILE`   | Sets the scratch document path. The default is `<user config dir>/tumi/scratch.tumi`. |
| `TUMI_CONFIG` | Sets the settings file path. The default is `<user config dir>/tumi/config.json`. |
| `TUMI_VIM`    | `1` turns vim keys on, and `0` turns them off, for this run. |

## Cheat sheet

The F1 cheat sheet in the editor shows the same examples, with results computed live.

### Arithmetic

| Input | Result |
|---|---|
| `2 + 3 * 4` | 14 |
| `(1 + 2) ^ 3` | 27 |
| `-2^2` | -4 |
| `17 mod 5` | 2 |
| `5!` | 120 |
| `2pi` | 6.28318531 |
| `1,000,000 / 3` | 333,333.3333 |

### Words and prose

| Input | Result |
|---|---|
| `8 times 9` | 72 |
| `100 divided by 4` | 25 |
| `Rent 1200 + utilities 150` | 1,350 |
| `I paid $20 for lunch and $5 tip` | $25 |

### Percentages

| Input | Result |
|---|---|
| `20% of 150` | 30 |
| `$80 + 15%` | $92 |
| `10% off $50` | $45 |
| `5% on $200` | $210 |
| `30 as a % of 120` | 25% |
| `20% of what is 30` | 150 |

### Units

| Input | Result |
|---|---|
| `5 km in miles` | 3.10685596 mi |
| `100 °F in °C` | 37.77777778 °C |
| `3 cups in ml` | 709.7647095 ml |
| `60 mph in km/h` | 96.56064 km/h |
| `1 GiB in MB` | 1,073.741824 MB |
| `10 km/h * 30 min` | 5 km |
| `30 sq ft in m²` | 2.7870912 m² |

### Currency

| Input | Result |
|---|---|
| `$30 + €20` | live rate |
| `100 EUR in GBP` | live rate |
| `5,000 JPY to USD` | live rate |
| `20 euros in dollars` | live rate |

### Crypto

| Input | Result |
|---|---|
| `0.5 BTC in USD` | live rate |
| `1 ETH in EUR` | live rate |
| `1000 DOGE in USD` | live rate |

### Dates and time zones

Results below assume it is noon UTC on Dec 6, 2026.

| Input | Result |
|---|---|
| `today + 3 weeks` | Sun, Dec 27, 2026 |
| `tomorrow - 1 month` | Sat, Nov 7, 2026 |
| `now in Tokyo` | Sun, Dec 6, 2026 at 9:00 PM JST |
| `London time` | 12:00 PM GMT |
| `3pm PST in Berlin` | 12:00 AM CET |
| `fromunix(1700000000)` | Tue, Nov 14, 2023 at 10:13 PM |
| `now in unix` | 1796558400 |

### Variables and totals

| Input | Result |
|---|---|
| `price = $40` | $40 |
| `qty = 3` | 3 |
| `price * qty` | $120 |
| `prev + 10%` | $132 |
| `sum` | $295 |
| `avg` | $73.75 |

### Formats

| Input | Result |
|---|---|
| `255 in hex` | 0xFF |
| `0xFF + 0x10` | 0x10F |
| `0b1010 + 0xF` | 0b11001 |
| `12 in binary` | 0b1100 |
| `1e6 in sci` | 1e+6 |
| `0x1F << 2` | 0x7C |

### Colors

| Input | Result |
|---|---|
| `#ff8800` | #FF8800 |
| `#f80` | #FF8800 |
| `#f00 + #00f` | #FF00FF |
| `#ff8800 in dec` | 16,746,496 |
| `16746496 in color` | #FF8800 |

### Functions and constants

| Input | Result |
|---|---|
| `sqrt 144` | 12 |
| `round(pi, 4)` | 3.1416 |
| `log(2, 1024)` | 10 |
| `max(3, 7)` | 7 |
| `gcd(12, 18)` | 6 |
| `pi` | 3.14159265 |
| `e` | 2.71828183 |

### Trigonometry (degrees by default)

| Input | Result |
|---|---|
| `sin(30)` | 0.5 |
| `tan 45` | 1 |
| `cos(pi rad)` | -1 |
| `asin(0.5)` | 30° |
| `atan2(1, 1)` | 45° |
| `sinh(1)` | 1.17520119 |
| `rad` | switches trig to radians |
| `sin(pi/2)` | 1 |
| `asin(1)` | 1.57079633 rad |
| `deg` | switches trig to degrees |

### Linear algebra

| Input | Result |
|---|---|
| `A = [1, 2; 3, 4]` | [1, 2; 3, 4] |
| `det(A)` | -2 |
| `inv(A)` | [-2, 1; 1.5, -0.5] |
| `A * [1; 1]` | [3; 7] |
| `A'` | [1, 3; 2, 4] |
| `rref([1, 2, 3; 4, 5, 6])` | [1, 0, -1; 0, 1, 2] |
| `solve([2, 1; 1, 3], [3; 5])` | [0.8; 1.4] |
| `eig([2, 0; 0, 3])` | [3; 2] |
| `cross([1,0,0],[0,1,0])` | [0, 0, 1] |

### Vectors and statistics

| Input | Result |
|---|---|
| `v = [1 2 3]` | [1, 2, 3] |
| `exp(v)` | [2.71828183, 7.3890561, 20.08553692] |
| `sum(v)` | 6 |
| `mean(v)` | 2 |
| `argmax([0.1 0.7 0.2])` | 2 |
| `softmax([1 2 3])` | [0.09003057, 0.24472847, 0.66524096] |
| `entropy(9, 5)` | 0.94028596 |
| `gain([9 5], [6 2], [3 3])` | 0.04812703 |
| `ncr(5, 2)` | 10 |
| `f1(0.8, 0.6)` | 0.68571429 |

### Functions and derivatives

| Input | Result |
|---|---|
| `f(x) = x^2 + 3x` | defines f |
| `f(2)` | 10 |
| `ddx(f(x), 2)` | 7 |
| `d2dx(x^3, 2)` | 12 |
| `ddx(sin(x), 0)` | 1 |

### Notation

| Input | Result |
|---|---|
| `# Header line` | header, no result |
| `Rent: $1,200` | $1,200 |
| `2 + 2 // comment` | 4 |
| `"quoted text" 5 + 5` | 10 |

### Keys

| Keys | Action |
|---|---|
| `^S` | save now (autosaves after 0.5s) |
| `^Y` | copy the current line's result |
| `^Z / alt+z  ^]` | undo / redo |
| `^R` | refresh exchange rates |
| `alt+← →  alt+b f` | move by word |
| `alt+⌫  ^W  alt+d` | delete word back / forward |
| `^K  ^U` | delete to end / start of line |
| `^A ^E  home end` | line start / end |
| `pgup pgdn` | page |
| `F1  ^_  esc` | toggle this help |
| `^Q  ^C` | save and quit |

### Vim keys (with `--vim`)

| Keys | Action |
|---|---|
| `i a I A o O` | insert; esc or ^[ back to normal |
| `h j k l  w b e  W B E` | move; a count repeats: 3w |
| `0 ^ $  gg G  { }` | line start / end, top / bottom, block |
| `f F t T  ; ,` | find a character in the line |
| `d c y + motion` | dd cc yy, diw ciw yap, d3w |
| `x X D C s S r J ~` | edit at the cursor |
| `p P  u ^R  .` | put, undo / redo, repeat change |
| `v V  o` | select characters / lines, other end |
| `:w :q :wq :x :q!` | save, quit (q! without saving) |
| `:12  :rates  :help` | go to line, refresh rates, this help |

## Code layout

- `cmd/tumi` holds the command-line entry point.
- `internal/calc` lexes, parses and evaluates each line.
- `internal/rates` fetches fiat and crypto rates and caches them.
- `internal/tui` is the full-screen editor, built on Bubble Tea.
