# nwcli

An order-aware command-line grammar for Go, with help output and shell
completion derived from it. You declare a tree of commands, flags and operands
once; `nwcli` routes and parses `argv`, renders help pages, reports parse errors
as typed values and answers completion requests. It has no dependencies beyond
the Go standard library.

Distinctive feature: flags can begin an *item* that owns its own fields, so
`create --item A --note x --item B --note y` is valid while a second `--note`
inside one item is an error. Flag parsers that collect flags without order
cannot express this.

Supported shells for completion: bash 4.4+, zsh 5.8+ and fish 3.4+. PowerShell
is not supported.

## Usage

```go
package main

import (
	"fmt"
	"os"

	"github.com/nerdwave-nick/nwcli"
)

func main() {
	app := &nwcli.Command{Name: "app", Summary: "Do things", Commands: []*nwcli.Command{
		{Name: "create", Summary: "Create items", Flags: []nwcli.Flag{
			{Name: "item", Usage: "Item `TITLE`", Fields: []nwcli.Flag{
				{Name: "note", Usage: "Item `NOTE`"},
			}},
		}},
	}}
	if err := app.Validate(); err != nil {
		panic(err)
	}
	parsed, err := app.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if parsed.Help { // -h, --help or the help command
		app.WriteHelp(os.Stdout, parsed.Path...)
		return
	}
	fmt.Printf("%+v\n", parsed)
}
```

A word that begins like a negative number, such as `-63` or `-13th`, is an operand
where a command takes any, unless a flag has that digit as its shorthand. Other words that begin with a dash need
`--` before them.

Operands can be typed one position at a time when they mean different
things. Completion then offers the right candidates for each position, and a
dynamic completer sees the operands given before the one it completes
(`Context.Operands`):

```go
{Name: "set", Operands: nwcli.Operands{Usage: "ROW STATE", Max: 2, Positions: []nwcli.Position{
	{Name: "ROW", Value: nwcli.Value{Kind: nwcli.Dynamic, Completer: "rows"}},
	{Name: "STATE", Value: nwcli.Value{Kind: nwcli.Choice, Choices: []string{"on", "off"}}},
}}}
```

Shell completion: serve `app.Complete(words, completers)` through
`nwcli.WriteCompletion` under a hidden command such as `__complete`, and print
the shell script with `nwcli.WriteScript(w, "bash", "app", "__complete")`.

## Machine-readable description

`app.Describe()` returns a `Description` of the whole tree, and
`app.WriteDescription(w)` writes it as JSON, for other programs (launchers,
assistants, documentation generators) that want to offer completion, help or
an interface for a tool without parsing its help text:

```json
{
  "nwcli": 1,
  "command": {
    "name": "app",
    "summary": "Do things",
    "commands": [
      {
        "name": "create",
        "summary": "Create items",
        "path": ["create"],
        "flags": [
          {"name": "item", "usage": "Item TITLE", "placeholder": "TITLE",
           "value": {"kind": "free"}, "repeat": "once",
           "fields": [{"name": "note", "usage": "Item NOTE", "placeholder": "NOTE",
                       "value": {"kind": "free"}, "repeat": "once"}]}
        ]
      }
    ]
  }
}
```

The details:
- Every command lists the flags that apply to it, its own first, then the
  inherited ones, which are marked `"inherited": true`. `Without` is already
  applied.
- Value kinds and repeat modes appear as words in the description. The
  grammar's own types (`Value`, `Flag`, …) have no custom JSON encoding:
  `Kind` and `Repeat` still encode as numbers.
- Dynamic values name their completer. A reader asks the program itself for
  those candidates, through its completion command. The program chooses that
  command's name, so the description doesn't contain it.
- `number` values may carry a `range`: an inclusive `min`, `max` or both
  (a missing side is open), and an optional `step` that allows only values
  that far apart, counted from `min`, else from `max`, else from 0. A bound
  off that grid is not allowed. Ranges are advisory: parsing doesn't enforce
  them, and the program checks values itself.
- Typed operand positions appear under `operands.positions`, each with its
  name and value. `operands.value` describes operands without a position, and
  is omitted when every allowed operand has one.
- `"nwcli"` is the format version. It changes only when existing readers
  would misread a description, so readers ignore unknown fields and treat an
  unknown kind as `free`.
- What every nwcli program accepts implicitly is not listed: `-h`/`--help`,
  the root's `help` command, and a bare `help` wherever a command's first
  operand is not free text.

## Provenance

`nwcli` was extracted, as a copy, from the `internal/nwcli` package of
[lit](https://github.com/nerdwave-nick/lit) (commit `3f2aed0`). lit's ADR 0001
explains why it exists: lit's argument grammar is order-dependent, and cobra
plus pflag collect flags without order, so lit ran two parsers that kept
disagreeing (repeatable-array flags, shadow copies of global flags, help-alias
rewrites, completion re-offering used flags). Replacing cobra with one grammar
that routing, help, error reporting and completion all read removed the
disagreement. The completion scripts are our own, so their behaviour (word
splitting at `:`, quoting, file fallback) is owned and tested in real
interactive shells (`shelltest`).

## Development

```sh
go vet ./... && go test -race ./...
```

The shell tests need bash, zsh and fish installed; without them they skip.
