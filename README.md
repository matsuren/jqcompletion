# Jq completion
![GitHub Release](https://img.shields.io/github/v/release/matsuren/jqcompletion)
![Codecov](https://img.shields.io/codecov/c/github/matsuren/jqcompletion)

Jq key and builtin completion tui app. Useful tool to construct a query for `jq`.

### Demo
![demo](.README/demo.gif)

## Installation

Download binary
```
# Get the latest release version
LATEST=$(curl -s https://api.github.com/repos/matsuren/jqcompletion/releases/latest | grep tag_name | cut -d '"' -f 4)

# For linux amd64 architecture
curl -L "https://github.com/matsuren/jqcompletion/releases/download/${LATEST}/jqcompletion_${LATEST#v}_linux_amd64.tar.gz" | tar -xz

# For macOS arm64 architecture
curl -L "https://github.com/matsuren/jqcompletion/releases/download/${LATEST}/jqcompletion_${LATEST#v}_darwin_arm64.tar.gz" | tar -xz

# Move to a directory in your PATH
mv jqcompletion $HOME/.local/bin
```

Or
```
go install github.com/matsuren/jqcompletion@latest
```

## Usage

```
jqcompletion sample.json
```

UI Keybindings
- Ctrl+p/n: Suggestions up/down
- Tab: Sync selected suggestion to Query
- `|`: Accept the highlighted suggestion and start the next stage. If your query already gives a result and you did not move the highlight, `|` is typed as usual.
- Enter: Evaluate query. In a value search, accept the highlighted suggestion.
- `/`: Search by value instead of key
- PgUp/PgDn: Scroll the output
- Ctrl+t: Switch the output between the JSON and its key tree
- Click on a line of the key tree: Query that key

### Builtins and lengths

Array lengths appear next to the suggestions, such as `.users  [3]`. A range such as `[0..3]` means that the arrays differ in length. The line above the output shows its type and size.

Completion offers `length`, `keys`, `map`, `select`, `sort_by`, `unique`, and `to_entries`, if they accept the current input. You can type every other jq builtin yourself.

| You type | You get |
| --- | --- |
| `users\|` | `.users \| length` and the other builtins for an array |
| `keys` | the keys of the whole file |
| `users\|sort_` Tab `age` Tab | `.users \| sort_by(.age)` |

If the file has a top-level key with the name of a builtin, such as `keys`, the bare name means the key. Type `. | keys` to use the builtin.

### Key tree

Ctrl+t shows the structure of the output without its values. The title then starts with `KEY TREE`. Ctrl+t does not change the query. For `data/sample.json`:

```
├ details  [3]
│ ├ color  string
│ └ size?  string
├ results  [2]
│ ├ level    string
│ └ message  string
├ tag      string
└ version  number
```

All items of an array share one branch. `size?` means that some items do not have the key. `number | null` means that the type differs.

Click on a line to put its path in the query. For example, a click on `color` gives `.details[].color`. The output and the tree then show only the part below that key. If the output is already the result of a query, the click adds the path to that query.

### Search by value

Type `/` and a part of the value. Each suggestion is a query that selects the array items with that value.

| You type | You get |
| --- | --- |
| `/tokyo` | `.users[] \| select(.city == "Tokyo")` |
| `/tokyo\|name` Tab | `.users[] \| select(.city == "Tokyo") \| .name` |

The search ignores case and does not find `null`. It shows up to 500 suggestions, with whole matches first. For a text longer than 60 characters, the query checks only the part that you typed, such as `contains("timeout")`.

### Long numbers

The app shows long numbers, such as IDs, with their exact digits. It also calculates with them exactly, but jq 1.7 rounds the result of a calculation. For example, `.id + 1` can give a different last digit in jq. jq 1.7 also rounds a long negative number in a comparison such as `.id == -1234567890123456789`.

## Inspiration

I got inspirations from the followings:

- `echo "" | fzf --print-query --preview 'jq {q} sample.json'`
- https://github.com/ynqa/jnv

## Development
Install mise and run the following to setup the environment
```
mise install
```
