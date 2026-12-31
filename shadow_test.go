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
