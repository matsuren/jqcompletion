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
go install github.com/matsuren/jqcompletion
```

## Usage

```
jqcompletion sample.json
```

UI Keybindings
- Ctrl+p/n: Suggestions up/down
- Tab: Sync selected suggestion to Query
- `|`: Accept the highlighted suggestion and start the next stage. If your query already gives a result and you did not move the highlight, `|` is typed as usual.
- Enter: Evaluate query
- PgUp/PgDn: Scroll the output

### Builtins and lengths

Array lengths appear next to the suggestions, such as `.users  [3]`. A range such as `[0..3]` means that the arrays differ in length. The line above the output shows its type and size.

Completion offers `length`, `keys`, `map`, `select`, `sort_by`, `unique`, and `to_entries`, if they accept the current input. You can type every other jq builtin yourself.

| You type | You get |
| --- | --- |
| `users\|` | `.users \| length` and the other builtins for an array |
| `keys` | the keys of the whole file |
| `users\|sort_` Tab `age` Tab | `.users \| sort_by(.age)` |

If the file has a top-level key with the name of a builtin, such as `keys`, the bare name means the key. Type `. | keys` to use the builtin.

## Inspiration

I got inspirations from the followings:

- `echo "" | fzf --print-query --preview 'jq {q} sample.json'`
- https://github.com/ynqa/jnv

## Development
Install mise and run the following to setup the environment
```
mise install
```
