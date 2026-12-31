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
	if item.Placeholder != "TITLE" || item.Usage != "Item TITLE" || len(item.Fields) != 2 || item.Fields[1].Repeat != Many {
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
	if get.Operands == nil || get.Operands.Max != Unlimited || get.Operands.Value.Kind != Dynamic || get.Operands.Value.Completer != "records" || get.Operands.Conflicts[0] != "all" {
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
	if format.Value == nil || format.Value.Kind != Choice || !reflect.DeepEqual(format.Value.Choices, []string{"text", "json"}) {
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

func TestKindAndRepeatText(t *testing.T) {
	for _, k := range []Kind{Free, Path, Dir, Choice, Dynamic} {
		text, err := k.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		var back Kind
		if err := back.UnmarshalText(text); err != nil || back != k {
			t.Errorf("kind %v round trip = %v, %v", k, back, err)
		}
	}
	for _, r := range []Repeat{Once, Many} {
		text, err := r.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		var back Repeat
		if err := back.UnmarshalText(text); err != nil || back != r {
			t.Errorf("repeat %v round trip = %v, %v", r, back, err)
		}
	}
	if _, err := Kind(42).MarshalText(); err == nil {
		t.Error("an unknown kind must not marshal")
	}
	var k Kind
	if err := k.UnmarshalText([]byte("bogus")); err == nil {
		t.Error("an unknown kind name must not unmarshal")
	}
	var r Repeat
	if err := r.UnmarshalText([]byte("twice")); err == nil {
		t.Error("an unknown repeat name must not unmarshal")
	}
	if Kind(42).String() != "Kind(42)" || Repeat(9).String() != "Repeat(9)" {
		t.Error("unknown values need a readable String")
	}
}
