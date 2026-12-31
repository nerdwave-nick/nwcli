package nwcli

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func describedSample() *Command {
	return &Command{
		Name:    "tool",
		Summary: "Manage records",
		Flags: []Flag{
			{Name: "verbose", Short: "v", Usage: "Log more", Switch: true},
			{Name: "format", Usage: "Output `FORMAT`", Value: Value{Kind: Choice, Choices: []string{"text", "json"}}},
		},
		Commands: []*Command{
			{
				Name:    "create",
				Summary: "Create records",
				Example: "  tool create --item A --note x",
				Flags: []Flag{
					{Name: "item", Usage: "Item `TITLE`", Fields: []Flag{
						{Name: "note", Usage: "Item `NOTE`"},
						{Name: "tag", Repeat: Many},
					}},
					{Name: "file", Value: Value{Kind: Path}},
				},
			},
			{
				Name:     "get",
				Without:  []string{"format"},
				Operands: Operands{Usage: "REF...", Max: Unlimited, Value: Value{Kind: Dynamic, Completer: "records"}, Conflicts: []string{"all"}},
				Flags:    []Flag{{Name: "all", Switch: true}},
			},
			{Name: "admin", Commands: []*Command{
				{Name: "purge", Flags: []Flag{{Name: "format", Usage: "Purge `MODE`"}}},
			}},
		},
	}
}

func TestDescribeMirrorsTheGrammar(t *testing.T) {
	root := describedSample()
	if err := root.Validate(); err != nil {
		t.Fatal(err)
	}
	d := root.Describe()
	if d.Format != DescriptionFormat || d.Command.Name != "tool" || d.Command.Path != nil {
		t.Fatalf("root = %+v", d)
	}

	create := d.Command.Commands[0]
	if !reflect.DeepEqual(create.Path, []string{"create"}) || create.Example == "" {
		t.Fatalf("create = %+v", create)
	}
	item := create.Flags[0]
	if item.Placeholder != "TITLE" || item.Usage != "Item TITLE" || len(item.Fields) != 2 || item.Fields[1].Repeat != "many" {
		t.Fatalf("item flag = %+v", item)
	}
	// Own flags first, then inherited ones from the root.
	var names []string
	for _, f := range create.Flags {
		names = append(names, f.Name)
		if (f.Name == "verbose" || f.Name == "format") != f.Inherited {
			t.Errorf("--%s inherited = %v", f.Name, f.Inherited)
		}
	}
	if strings.Join(names, ",") != "item,file,verbose,format" {
		t.Fatalf("create flags = %v", names)
	}

	get := d.Command.Commands[1]
	if get.Operands == nil || get.Operands.Max != Unlimited || get.Operands.Value == nil || get.Operands.Value.Kind != "dynamic" || get.Operands.Value.Completer != "records" || get.Operands.Conflicts[0] != "all" {
		t.Fatalf("get operands = %+v", get.Operands)
	}
	for _, f := range get.Flags {
		if f.Name == "format" {
			t.Error("Without must remove the inherited --format from get")
		}
	}

	purge := d.Command.Commands[2].Commands[0]
	if !reflect.DeepEqual(purge.Path, []string{"admin", "purge"}) {
		t.Fatalf("purge path = %v", purge.Path)
	}
	for _, f := range purge.Flags {
		if f.Name == "format" && (f.Inherited || f.Placeholder != "MODE") {
			t.Errorf("own --format must shadow the inherited one: %+v", f)
		}
	}
	if d.Command.Commands[2].Operands != nil {
		t.Error("a command without operands must not describe any")
	}
}

func TestDescribeSwitchesHaveNoValue(t *testing.T) {
	d := describedSample().Describe()
	verbose := d.Command.Flags[0]
	if !verbose.Switch || verbose.Value != nil || verbose.Placeholder != "" || verbose.Short != "v" {
		t.Fatalf("switch = %+v", verbose)
	}
	format := d.Command.Flags[1]
	if format.Value == nil || format.Value.Kind != "choice" || !reflect.DeepEqual(format.Value.Choices, []string{"text", "json"}) {
		t.Fatalf("choice flag = %+v", format)
	}
}

func TestWriteDescriptionIsStableJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := describedSample().WriteDescription(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		`"nwcli": 1`,
		`"kind": "choice"`,
		`"kind": "dynamic"`,
		`"completer": "records"`,
		`"repeat": "many"`,
		`"repeat": "once"`,
		`"max": -1`,
		`"inherited": true`,
		`"path": [`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("description lacks %s", want)
		}
	}
	// Decoding gives back the same Description.
	var back Description
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, describedSample().Describe()) {
		t.Fatal("description does not round-trip through JSON")
	}
}

func TestDescribeDoesNotAliasTheTree(t *testing.T) {
	root := describedSample()
	d := root.Describe()
	d.Command.Flags[1].Value.Choices[0] = "changed"
	d.Command.Commands[1].Operands.Conflicts[0] = "changed"
	if root.Flags[1].Value.Choices[0] != "text" || root.Commands[1].Operands.Conflicts[0] != "all" {
		t.Fatal("changing a Description changed the command tree")
	}
}

func TestKindAndRepeatNames(t *testing.T) {
	for kind, name := range map[Kind]string{Free: "free", Path: "path", Dir: "dir", Choice: "choice", Dynamic: "dynamic", Kind(42): "Kind(42)"} {
		if kind.String() != name {
			t.Errorf("%d.String() = %q, want %q", int(kind), kind.String(), name)
		}
	}
	for repeat, name := range map[Repeat]string{Once: "once", Many: "many", Repeat(9): "Repeat(9)"} {
		if repeat.String() != name {
			t.Errorf("%d.String() = %q, want %q", int(repeat), repeat.String(), name)
		}
	}
}

// The description must not change how the grammar's own types encode.
func TestGrammarTypesKeepTheirJSONEncoding(t *testing.T) {
	out, err := json.Marshal(Value{Kind: Choice, Choices: []string{"a"}})
	if err != nil || string(out) != `{"Kind":3,"Choices":["a"],"Completer":"","Range":null}` {
		t.Fatalf("Value encodes as %s, %v", out, err)
	}
	var v Value
	if err := json.Unmarshal([]byte(`{"Kind":4,"Completer":"x"}`), &v); err != nil || v.Kind != Dynamic {
		t.Fatalf("numeric kind no longer decodes: %+v, %v", v, err)
	}
}

func TestDescribeOmitsUnusableOperandValue(t *testing.T) {
	root := &Command{Name: "app", Commands: []*Command{
		{Name: "set", Operands: Operands{Usage: "ROW STATE", Max: 2, Positions: []Position{{Name: "ROW"}, {Name: "STATE"}}}},
		{Name: "add", Operands: Operands{Usage: "ROW FILE...", Max: Unlimited, Positions: []Position{{Name: "ROW"}}, Value: Value{Kind: Path}}},
	}}
	d := root.Describe()
	if v := d.Command.Commands[0].Operands.Value; v != nil {
		t.Errorf("set: every operand has a position, yet value = %+v", v)
	}
	if v := d.Command.Commands[1].Operands.Value; v == nil || v.Kind != "path" {
		t.Errorf("add: operands after the position take value, got %+v", v)
	}
	var buf bytes.Buffer
	if err := root.WriteDescription(&buf); err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Command struct {
			Commands []struct {
				Operands map[string]json.RawMessage `json:"operands"`
			} `json:"commands"`
		} `json:"command"`
	}
	if err := json.Unmarshal(buf.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw.Command.Commands[0].Operands["value"]; ok {
		t.Error("set: operands.value written although no operand can use it")
	}
	if _, ok := raw.Command.Commands[1].Operands["value"]; !ok {
		t.Error("add: operands.value missing")
	}
}
