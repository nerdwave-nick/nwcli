package nwcli

import (
	"reflect"
	"strings"
	"testing"
)

func TestValidateRejectsCollisionsWithInheritedFields(t *testing.T) {
	for name, root := range map[string]*Command{
		"own flag vs inherited field": {Name: "app",
			Flags:    []Flag{{Name: "item", Fields: []Flag{{Name: "note"}}}},
			Commands: []*Command{{Name: "c", Flags: []Flag{{Name: "note", Switch: true}}}}},
		"inherited flag vs inherited field": {Name: "app",
			Flags: []Flag{{Name: "item", Fields: []Flag{{Name: "note"}}}},
			Commands: []*Command{{Name: "mid", Flags: []Flag{{Name: "note", Switch: true}},
				Commands: []*Command{{Name: "leaf"}}}}},
	} {
		err := root.Validate()
		if err == nil || !strings.Contains(err.Error(), "collides with") || !strings.Contains(err.Error(), "field --note of --item") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestValidateAllowsResolvableShadowing(t *testing.T) {
	for name, root := range map[string]*Command{
		"own flag shadows inherited flag": {Name: "app",
			Flags:    []Flag{{Name: "format"}},
			Commands: []*Command{{Name: "c", Flags: []Flag{{Name: "format", Switch: true}}}}},
		"withheld item flag frees its field names": {Name: "app",
			Flags:    []Flag{{Name: "item", Fields: []Flag{{Name: "note"}}}},
			Commands: []*Command{{Name: "c", Without: []string{"item"}, Flags: []Flag{{Name: "note", Switch: true}}}}},
	} {
		if err := root.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCompletionSkipsValuesOfWithheldFlags(t *testing.T) {
	var seen Context
	root := &Command{Name: "app",
		Flags: []Flag{{Name: "fmt", Value: Value{Kind: Choice, Choices: []string{"json", "text"}}}},
		Commands: []*Command{{Name: "go", Without: []string{"fmt"}, Operands: Operands{
			Usage: "A B", Max: 2,
			Positions: []Position{
				{Name: "A", Value: Value{Kind: Choice, Choices: []string{"x", "y"}}},
				{Name: "B", Value: Value{Kind: Dynamic, Completer: "b"}},
			},
		}}},
	}
	if err := root.Validate(); err != nil {
		t.Fatal(err)
	}
	completers := map[string]Completer{"b": func(ctx Context) ([]Candidate, Directive) {
		seen = ctx
		return []Candidate{{Value: "b1"}}, NoFiles
	}}
	cands, _ := root.Complete([]string{"--fmt", "json", "go", ""}, completers)
	if values(cands) != "x,y" {
		t.Fatalf("first operand after a withheld flag's value: %q", values(cands))
	}
	cands, _ = root.Complete([]string{"--fmt", "json", "go", "x", ""}, completers)
	if values(cands) != "b1" || !reflect.DeepEqual(seen.Operands, []string{"x"}) {
		t.Fatalf("second operand: %q, completer saw %v", values(cands), seen.Operands)
	}
	// A flag's value given inline doesn't consume the next word.
	cands, _ = root.Complete([]string{"--fmt=json", "go", ""}, completers)
	if values(cands) != "x,y" {
		t.Fatalf("inline value: %q", values(cands))
	}
}

func TestInheritedFieldsShadowLikeOwnFields(t *testing.T) {
	root := &Command{Name: "app",
		Flags: []Flag{{Name: "note", Switch: true}},
		Commands: []*Command{{Name: "mid",
			Flags:    []Flag{{Name: "item", Fields: []Flag{{Name: "note"}}}},
			Commands: []*Command{{Name: "leaf"}}}}}
	if err := root.Validate(); err != nil {
		t.Fatalf("a field shadowing a farther flag must be valid at every depth: %v", err)
	}
	for _, path := range [][]string{{"mid"}, {"mid", "leaf"}} {
		for _, f := range root.Resolve(path...).Flags {
			if f.Name == "note" {
				t.Errorf("%v: root --note must be shadowed by the item field", path)
			}
		}
	}
	p, err := root.Parse([]string{"mid", "leaf", "--item", "a", "--note", "x"})
	if err != nil || len(p.Items) != 1 || p.Items[0].Fields["note"][0] != "x" {
		t.Fatalf("parse = %+v, %v", p, err)
	}
}

func TestCollisionHintNamesTheFlagToWithhold(t *testing.T) {
	root := &Command{Name: "app",
		Flags:    []Flag{{Name: "item", Fields: []Flag{{Name: "note"}}}},
		Commands: []*Command{{Name: "c", Flags: []Flag{{Name: "note", Switch: true}}}}}
	if err := root.Validate(); err == nil || !strings.Contains(err.Error(), "withhold --item with Without") {
		t.Fatalf("err = %v", err)
	}
}

func TestCompletionWithheldFlagAfterTheCommand(t *testing.T) {
	root := &Command{Name: "app",
		Flags: []Flag{{Name: "fmt"}},
		Commands: []*Command{{Name: "go", Without: []string{"fmt"}, Operands: Operands{
			Usage: "A", Max: 1, Value: Value{Kind: Choice, Choices: []string{"-a", "-b", "x"}},
		}}}}
	if err := root.Validate(); err != nil {
		t.Fatal(err)
	}
	if cands, _ := root.Complete([]string{"go", "--fmt", "json", ""}, nil); values(cands) != "-a,-b,x" {
		t.Fatalf("withheld flag after the command: %q", values(cands))
	}
	// A word starting with -- is never a flag value, so -- keeps its meaning.
	if cands, _ := root.Complete([]string{"--fmt", "--", "go", "-"}, nil); values(cands) != "-a,-b" {
		t.Fatalf("after --: %q", values(cands))
	}
}
