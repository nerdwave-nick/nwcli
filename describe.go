package nwcli

import (
	"encoding/json"
	"fmt"
	"io"
)

// DescriptionFormat is the version of the Description layout. It changes
// only when a change would break existing readers.
const DescriptionFormat = 1

// Description is a machine-readable snapshot of a command tree, for other
// programs to offer completion, help or an interface for a tool without
// running it repeatedly. It mirrors the grammar with JSON-friendly types:
// kinds and repeat modes are words, and every command lists the flags that
// apply to it, including inherited ones.
//
// The implicit -h/--help flag of every command and the root's help command
// are not listed; every nwcli program accepts them.
type Description struct {
	Format  int                `json:"nwcli"`
	Command CommandDescription `json:"command"`
}

// CommandDescription describes one command and, recursively, its
// subcommands.
type CommandDescription struct {
	Name        string `json:"name"`
	Summary     string `json:"summary,omitempty"`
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
	// Value describes the operands without a position of their own.
	Value     ValueDescription      `json:"value"`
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
	Repeat      Repeat            `json:"repeat"`
	Fields      []FlagDescription `json:"fields,omitempty"`
	Inherited   bool              `json:"inherited,omitempty"`
}

// ValueDescription describes a flag value or operands.
type ValueDescription struct {
	Kind      Kind     `json:"kind"`
	Choices   []string `json:"choices,omitempty"`
	Completer string   `json:"completer,omitempty"`
}

// Describe returns a Description of c and its whole subtree. Call Validate
// first: Describe reports the tree as declared, consistent or not.
func (c *Command) Describe() Description {
	return Description{Format: DescriptionFormat, Command: c.describe(c, nil)}
}

// WriteDescription writes c's Description as indented JSON.
func (c *Command) WriteDescription(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(c.Describe())
}

func (c *Command) describe(root *Command, path []string) CommandDescription {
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
			Value:     describeValue(o.Value),
			Conflicts: append([]string(nil), o.Conflicts...),
		}
		for _, p := range o.Positions {
			d.Operands.Positions = append(d.Operands.Positions, PositionDescription{Name: p.Name, Value: describeValue(p.Value)})
		}
	}
	for _, f := range node.Flags {
		d.Flags = append(d.Flags, describeFlag(f))
	}
	for _, child := range node.Commands {
		d.Commands = append(d.Commands, c.describe(root, append(append([]string{}, path...), child.Name)))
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
		Repeat:      f.Repeat,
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
	return ValueDescription{Kind: v.Kind, Choices: append([]string(nil), v.Choices...), Completer: v.Completer}
}

var kindNames = map[Kind]string{Free: "free", Path: "path", Dir: "dir", Choice: "choice", Dynamic: "dynamic"}

// String returns the kind's name as used in a Description: "free", "path",
// "dir", "choice" or "dynamic".
func (k Kind) String() string {
	if name, ok := kindNames[k]; ok {
		return name
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

// MarshalText encodes the kind by name.
func (k Kind) MarshalText() ([]byte, error) {
	if _, ok := kindNames[k]; !ok {
		return nil, fmt.Errorf("nwcli: unknown kind %d", int(k))
	}
	return []byte(k.String()), nil
}

// UnmarshalText decodes a kind name.
func (k *Kind) UnmarshalText(text []byte) error {
	for kind, name := range kindNames {
		if name == string(text) {
			*k = kind
			return nil
		}
	}
	return fmt.Errorf("nwcli: unknown kind %q", text)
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

// MarshalText encodes the repeat mode by name.
func (r Repeat) MarshalText() ([]byte, error) {
	if _, ok := repeatNames[r]; !ok {
		return nil, fmt.Errorf("nwcli: unknown repeat mode %d", int(r))
	}
	return []byte(r.String()), nil
}

// UnmarshalText decodes a repeat mode name.
func (r *Repeat) UnmarshalText(text []byte) error {
	for repeat, name := range repeatNames {
		if name == string(text) {
			*r = repeat
			return nil
		}
	}
	return fmt.Errorf("nwcli: unknown repeat mode %q", text)
}
