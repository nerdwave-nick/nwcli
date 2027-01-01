package nwcli

import (
	"encoding/json"
	"fmt"
	"io"
)

// DescriptionFormat is the version of the Description layout. It changes only
// when existing readers would misread a description: a field removed, renamed
// or changed in meaning. Adding fields or value kinds does not change it, so
// readers must ignore unknown fields and treat an unknown kind as "free". A
// reader that meets a higher format than it knows should not trust the rest.
//
// Ranges are advisory (parsing doesn't enforce them), so fields added to them,
// like "step", don't change the format either: a reader that ignores one
// only offers a wider set of values.
const DescriptionFormat = 1

// Description is a machine-readable snapshot of a command tree, for other
// programs to offer completion, help or an interface for a tool without
// running it repeatedly. It mirrors the grammar with JSON-friendly types:
// kinds and repeat modes are words, and every command lists the flags that
// apply to it, including inherited ones.
//
// Implicit parts of every nwcli program are not listed: the -h/--help flag of
// every command, the root's help command, and the bare help word, which asks
// for help wherever a command's first operand is not free text. Nor is the
// program's completion command: the program chooses its name (lexmechanic
// helpers use __complete).
type Description struct {
	Format  int                `json:"nwcli"`
	Command CommandDescription `json:"command"`
}

// CommandDescription describes one command and, recursively, its
// subcommands.
type CommandDescription struct {
	Name    string `json:"name"`
	Summary string `json:"summary,omitempty"`
	// Description is the command's help text as declared. Unlike help pages,
	// it does not fall back to Summary.
	Description string `json:"description,omitempty"`
	Example     string `json:"example,omitempty"`
	// Path is the command's position below the root, empty for the root
	// itself: the words a user types after the program name.
	Path     []string             `json:"path,omitempty"`
	Operands *OperandsDescription `json:"operands,omitempty"`
	// Flags are the flags that apply to the command: its own first, then the
	// inherited ones, closest ancestor first (see Command.Resolve).
	Flags    []FlagDescription    `json:"flags,omitempty"`
	Commands []CommandDescription `json:"commands,omitempty"`
}

// OperandsDescription describes a command's positional arguments.
type OperandsDescription struct {
	Usage string `json:"usage"`
	Max   int    `json:"max"` // Unlimited (-1) for any number
	// Value describes the operands without a position of their own. It is
	// omitted when there can be none: when every allowed operand has a
	// position.
	Value     *ValueDescription     `json:"value,omitempty"`
	Positions []PositionDescription `json:"positions,omitempty"`
	Conflicts []string              `json:"conflicts,omitempty"`
}

// PositionDescription describes one positional operand.
type PositionDescription struct {
	Name  string           `json:"name"`
	Value ValueDescription `json:"value"`
}

// FlagDescription describes one flag.
type FlagDescription struct {
	Name  string `json:"name"`
	Short string `json:"short,omitempty"`
	// Usage is the help text with the value's placeholder unquoted, as help
	// pages show it; Placeholder is that name ("value" when none is quoted,
	// empty for switches).
	Usage       string            `json:"usage,omitempty"`
	Placeholder string            `json:"placeholder,omitempty"`
	Switch      bool              `json:"switch,omitempty"`
	Value       *ValueDescription `json:"value,omitempty"` // nil for switches
	Repeat      string            `json:"repeat"`          // "once" or "many"
	Fields      []FlagDescription `json:"fields,omitempty"`
	// Inherited marks a top-level flag declared by an ancestor. The fields
	// of an inherited item flag are not marked themselves.
	Inherited bool `json:"inherited,omitempty"`
}

// ValueDescription describes a flag value or operands.
type ValueDescription struct {
	Kind      string            `json:"kind"` // "free", "path", "dir", "choice", "dynamic" or "number"
	Choices   []string          `json:"choices,omitempty"`
	Completer string            `json:"completer,omitempty"`
	Range     *RangeDescription `json:"range,omitempty"`
}

// RangeDescription describes the bounds of a number value (see Range). A
// missing bound leaves that side open. A step allows only the values that far
// apart, counted from min, or from max when only max is given, or from 0; a
// bound off that grid is not allowed, and without a step every value between
// the bounds is.
type RangeDescription struct {
	Min  *float64 `json:"min,omitempty"`
	Max  *float64 `json:"max,omitempty"`
	Step *float64 `json:"step,omitempty"`
}

// Describe returns a Description of c and its whole subtree. Call Validate
// first: Describe reports the tree as declared, consistent or not.
func (c *Command) Describe() Description {
	return Description{Format: DescriptionFormat, Command: describeCommand(c, nil)}
}

// WriteDescription writes c's Description as indented JSON. It fails only
// when writing fails.
func (c *Command) WriteDescription(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(c.Describe())
}

func describeCommand(root *Command, path []string) CommandDescription {
	node := root.Resolve(path...)
	d := CommandDescription{
		Name:        node.Name,
		Summary:     node.Summary,
		Description: node.Description,
		Example:     node.Example,
		Path:        append([]string(nil), path...),
	}
	if o := node.Operands; o.Max != 0 {
		d.Operands = &OperandsDescription{
			Usage:     o.Usage,
			Max:       o.Max,
			Conflicts: append([]string(nil), o.Conflicts...),
		}
		if o.Max == Unlimited || o.Max > len(o.Positions) {
			v := describeValue(o.Value)
			d.Operands.Value = &v
		}
		for _, p := range o.Positions {
			d.Operands.Positions = append(d.Operands.Positions, PositionDescription{Name: p.Name, Value: describeValue(p.Value)})
		}
	}
	for _, f := range node.Flags {
		d.Flags = append(d.Flags, describeFlag(f))
	}
	for _, child := range node.Commands {
		d.Commands = append(d.Commands, describeCommand(root, append(append([]string{}, path...), child.Name)))
	}
	return d
}

func describeFlag(f Flag) FlagDescription {
	placeholder, usage := unquoteUsage(f)
	d := FlagDescription{
		Name:        f.Name,
		Short:       f.Short,
		Usage:       usage,
		Placeholder: placeholder,
		Switch:      f.Switch,
		Repeat:      f.Repeat.String(),
		Inherited:   f.Inherited,
	}
	if !f.Switch {
		v := describeValue(f.Value)
		d.Value = &v
	}
	for _, field := range f.Fields {
		d.Fields = append(d.Fields, describeFlag(field))
	}
	return d
}

func describeValue(v Value) ValueDescription {
	d := ValueDescription{Kind: v.Kind.String(), Choices: append([]string(nil), v.Choices...), Completer: v.Completer}
	if v.Range != nil {
		d.Range = &RangeDescription{Min: copyFloat(v.Range.Min), Max: copyFloat(v.Range.Max), Step: copyFloat(v.Range.Step)}
	}
	return d
}

var kindNames = map[Kind]string{Free: "free", Path: "path", Dir: "dir", Choice: "choice", Dynamic: "dynamic", Number: "number"}

// String returns the kind's name, as used in a Description: "free", "path",
// "dir", "choice", "dynamic" or "number".
func (k Kind) String() string {
	if name, ok := kindNames[k]; ok {
		return name
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

var repeatNames = map[Repeat]string{Once: "once", Many: "many"}

// String returns the repeat mode's name as used in a Description: "once" or
// "many".
func (r Repeat) String() string {
	if name, ok := repeatNames[r]; ok {
		return name
	}
	return fmt.Sprintf("Repeat(%d)", int(r))
}

func copyFloat(f *float64) *float64 {
	if f == nil {
		return nil
	}
	v := *f
	return &v
}
