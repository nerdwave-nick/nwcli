package nwcli

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

// mixer has a command whose operands mean different things: a row, then a
// state for it.
func mixer(seen *Context) (*Command, map[string]Completer) {
	root := &Command{Name: "mixer", Commands: []*Command{
		{Name: "mute", Commands: []*Command{
			{Name: "set", Operands: Operands{
				Usage: "ROW STATE",
				Max:   2,
				Positions: []Position{
					{Name: "ROW", Value: Value{Kind: Dynamic, Completer: "rows"}},
					{Name: "STATE", Value: Value{Kind: Choice, Choices: []string{"on", "off"}}},
				},
			}},
			{Name: "attach", Operands: Operands{
				Usage:     "ROW FILE...",
				Max:       Unlimited,
				Positions: []Position{{Name: "ROW", Value: Value{Kind: Dynamic, Completer: "rows"}}},
				Value:     Value{Kind: Path},
			}},
			{Name: "say", Operands: Operands{
				Usage:     "TEXT",
				Max:       1,
				Positions: []Position{{Name: "TEXT", Value: Value{Kind: Free}}},
			}},
		}},
	}}
	completers := map[string]Completer{
		"rows": func(ctx Context) ([]Candidate, Directive) {
			*seen = ctx
			return []Candidate{{Value: "mic", Description: "Microphone row"}, {Value: "2B"}}, NoFiles
		},
	}
	return root, completers
}

func TestOperandsValueAt(t *testing.T) {
	o := Operands{Value: Value{Kind: Path}, Positions: []Position{{Name: "A", Value: Value{Kind: Dir}}}}
	if o.ValueAt(0).Kind != Dir || o.ValueAt(1).Kind != Path || o.ValueAt(-1).Kind != Path {
		t.Fatalf("ValueAt = %v %v %v", o.ValueAt(0).Kind, o.ValueAt(1).Kind, o.ValueAt(-1).Kind)
	}
	if (Operands{Value: Value{Kind: Choice}}).ValueAt(3).Kind != Choice {
		t.Fatal("without positions every operand takes Value")
	}
}

func TestCompleteOperandsByPosition(t *testing.T) {
	var seen Context
	root, completers := mixer(&seen)
	if err := root.Validate(); err != nil {
		t.Fatal(err)
	}

	cands, d := root.Complete([]string{"mute", "set", ""}, completers)
	if values(cands) != "mic,2B" || d != NoFiles || len(seen.Operands) != 0 {
		t.Fatalf("first position: %q %d, operands %v", values(cands), d, seen.Operands)
	}
	cands, _ = root.Complete([]string{"mute", "set", "mic", ""}, completers)
	if values(cands) != "on,off" {
		t.Fatalf("second position: %q", values(cands))
	}
	cands, _ = root.Complete([]string{"mute", "set", "mic", "o"}, completers)
	if values(cands) != "on,off" {
		t.Fatalf("second position with prefix: %q", values(cands))
	}
	if cands, _ := root.Complete([]string{"mute", "set", "mic", "on", ""}, completers); len(cands) != 0 {
		t.Fatalf("beyond Max: %q", values(cands))
	}

	// Operands after the last position take Value; completers see the
	// operands given so far.
	if cands, _ := root.Complete([]string{"mute", "attach", ""}, completers); values(cands) != "mic,2B" {
		t.Fatalf("attach first operand: %q", values(cands))
	}
	for _, args := range [][]string{{"mute", "attach", "mic", "no"}, {"mute", "attach", "mic", "a.wav", "b"}} {
		if cands, d := root.Complete(args, completers); len(cands) != 0 || d != Files {
			t.Fatalf("%v: operands after the positions must take Value (Path): %q %d", args, values(cands), d)
		}
	}
}

func TestCompleterSeesEarlierOperands(t *testing.T) {
	var seen Context
	root := &Command{Name: "app", Operands: Operands{
		Usage: "A B", Max: 2,
		Positions: []Position{
			{Name: "A", Value: Value{Kind: Free}},
			{Name: "B", Value: Value{Kind: Dynamic, Completer: "b"}},
		},
	}}
	completers := map[string]Completer{"b": func(ctx Context) ([]Candidate, Directive) {
		seen = ctx
		return nil, NoFiles
	}}
	root.Complete([]string{"first", "--", "x"}, completers)
	if !reflect.DeepEqual(seen.Operands, []string{"first"}) || seen.Prefix != "x" {
		t.Fatalf("context = %+v", seen)
	}
}

func TestHelpWordFollowsTheFirstPosition(t *testing.T) {
	var seen Context
	root, _ := mixer(&seen)
	// "say" takes free text first, so "help" is an operand there ...
	if r := root.Route([]string{"mute", "say", "help"}); r.Help {
		t.Fatal("help must be an operand where the first position is free text")
	}
	// ... while "set" takes a row first, so "help" asks for help.
	if r := root.Route([]string{"mute", "set", "help"}); !r.Help {
		t.Fatal("help must ask for help where the first position is not free text")
	}
}

func TestValidatePositions(t *testing.T) {
	for name, tc := range map[string]struct {
		o    Operands
		want string
	}{
		"more positions than operands": {Operands{Usage: "A", Max: 1, Positions: []Position{{Name: "A"}, {Name: "B"}}}, "2 operand positions but at most 1"},
		"unnamed position":             {Operands{Usage: "A", Max: 1, Positions: []Position{{}}}, "operand position 1 needs a name of its own"},
		"duplicate position name":      {Operands{Usage: "A B", Max: 2, Positions: []Position{{Name: "A"}, {Name: "A"}}}, "operand position 2 needs a name of its own"},
		"bad position value":           {Operands{Usage: "A", Max: 1, Positions: []Position{{Name: "A", Value: Value{Kind: Choice}}}}, "operand A: choice without choices"},
	} {
		err := (&Command{Name: "app", Operands: tc.o}).Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
	unlimited := &Command{Name: "app", Operands: Operands{Usage: "A B...", Max: Unlimited, Positions: []Position{{Name: "A"}, {Name: "B"}, {Name: "C"}}}}
	if err := unlimited.Validate(); err != nil {
		t.Fatalf("unlimited operands allow any number of positions: %v", err)
	}
}

func TestDescribePositions(t *testing.T) {
	var seen Context
	root, _ := mixer(&seen)
	set := root.Describe().Command.Commands[0].Commands[0]
	if set.Operands == nil || len(set.Operands.Positions) != 2 {
		t.Fatalf("set operands = %+v", set.Operands)
	}
	row, state := set.Operands.Positions[0], set.Operands.Positions[1]
	if row.Name != "ROW" || row.Value.Kind != "dynamic" || row.Value.Completer != "rows" {
		t.Fatalf("ROW = %+v", row)
	}
	if state.Name != "STATE" || state.Value.Kind != "choice" || !reflect.DeepEqual(state.Value.Choices, []string{"on", "off"}) {
		t.Fatalf("STATE = %+v", state)
	}
}

func TestValidateRejectsDeclaredInherited(t *testing.T) {
	for _, root := range []*Command{
		{Name: "app", Flags: []Flag{{Name: "x", Switch: true, Inherited: true}}},
		{Name: "app", Flags: []Flag{{Name: "item", Fields: []Flag{{Name: "note", Inherited: true}}}}},
	} {
		if err := root.Validate(); err == nil || !strings.Contains(err.Error(), "Inherited is set by Resolve") {
			t.Errorf("err = %v", err)
		}
	}
}

func TestNumberValues(t *testing.T) {
	root := &Command{Name: "app", Commands: []*Command{
		{Name: "level", Operands: Operands{Usage: "ROW LEVEL", Max: 2, Positions: []Position{
			{Name: "ROW", Value: Value{Kind: Choice, Choices: []string{"1A", "2B"}}},
			{Name: "LEVEL", Value: Value{Kind: Number, Range: Between(0, 1)}},
		}}},
		{Name: "gain", Flags: []Flag{
			{Name: "db", Value: Value{Kind: Number}},
			{Name: "boost", Value: Value{Kind: Number, Range: AtLeast(1)}},
			{Name: "cut", Value: Value{Kind: Number, Range: AtMost(0)}},
		}},
	}}
	if err := root.Validate(); err != nil {
		t.Fatal(err)
	}
	if cands, d := root.Complete([]string{"level", "2B", ""}, nil); len(cands) != 0 || d != NoFiles {
		t.Fatalf("a number offers no candidates and no files: %q %d", values(cands), d)
	}
	d := root.Describe()
	level := d.Command.Commands[0].Operands.Positions[1].Value
	if level.Kind != "number" || level.Range == nil || *level.Range.Min != 0 || *level.Range.Max != 1 {
		t.Fatalf("described level = %+v", level)
	}
	gain := d.Command.Commands[1].Flags
	if gain[0].Value.Range != nil {
		t.Errorf("unbounded number = %+v", gain[0].Value.Range)
	}
	if r := gain[1].Value.Range; r == nil || *r.Min != 1 || r.Max != nil {
		t.Errorf("at least 1 = %+v", r)
	}
	if r := gain[2].Value.Range; r == nil || r.Min != nil || *r.Max != 0 {
		t.Errorf("at most 0 = %+v", r)
	}
	// Bounds of 0 are kept, open sides are omitted, and the JSON round-trips.
	var buf bytes.Buffer
	if err := root.WriteDescription(&buf); err != nil {
		t.Fatal(err)
	}
	for value, want := range map[*ValueDescription]string{&level: `{"min":0,"max":1}`, gain[1].Value: `{"min":1}`, gain[2].Value: `{"max":0}`} {
		if got, _ := json.Marshal(value.Range); string(got) != want {
			t.Errorf("range encodes as %s, want %s", got, want)
		}
	}
	var back Description
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil || !reflect.DeepEqual(back, d) {
		t.Fatalf("range does not round-trip: %v", err)
	}
	// The description doesn't share bounds with the tree.
	*d.Command.Commands[1].Flags[1].Value.Range.Min = 99
	if *root.Commands[1].Flags[1].Value.Range.Min != 1 {
		t.Error("changing a description changed the tree")
	}

	nan, inf := math.NaN(), math.Inf(1)
	for name, v := range map[string]Value{
		"range on a choice":  {Kind: Choice, Choices: []string{"a"}, Range: AtMost(1)},
		"empty range":        {Kind: Number, Range: &Range{}},
		"min above max":      {Kind: Number, Range: Between(2, 1)},
		"infinite bound":     {Kind: Number, Range: AtLeast(-inf)},
		"not a number bound": {Kind: Number, Range: &Range{Max: &nan}},
	} {
		err := (&Command{Name: "app", Flags: []Flag{{Name: "x", Value: v}}}).Validate()
		if err == nil || !strings.Contains(err.Error(), "range") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := (&Command{Name: "app", Flags: []Flag{{Name: "x", Value: Value{Kind: Number, Range: Between(5, 5)}}}}).Validate(); err != nil {
		t.Errorf("a single-value range is valid: %v", err)
	}
}

func TestRangeSteps(t *testing.T) {
	presets := Value{Kind: Number, Range: Between(0, 999).Every(1)}
	root := &Command{Name: "app", Flags: []Flag{
		{Name: "preset", Value: presets},
		{Name: "even", Value: Value{Kind: Number, Range: (*Range)(nil).Every(2)}},
		{Name: "down", Value: Value{Kind: Number, Range: AtMost(0).Every(0.5)}},
	}}
	if err := root.Validate(); err != nil {
		t.Fatal(err)
	}
	flags := root.Describe().Command.Flags
	for i, want := range []string{`{"min":0,"max":999,"step":1}`, `{"step":2}`, `{"max":0,"step":0.5}`} {
		if got, _ := json.Marshal(flags[i].Value.Range); string(got) != want {
			t.Errorf("--%s range = %s, want %s", flags[i].Name, got, want)
		}
	}
	// Every copies: the original range keeps no step.
	base := Between(0, 10)
	if stepped := base.Every(1); base.Step != nil || *stepped.Step != 1 || *stepped.Max != 10 {
		t.Fatal("Every must return a stepped copy")
	}
	nan, inf := math.NaN(), math.Inf(1)
	zero, negative := 0.0, -1.0
	for name, r := range map[string]*Range{
		"zero step":              Between(0, 1).Every(zero),
		"negative step":          Between(0, 1).Every(negative),
		"infinite step":          AtLeast(0).Every(inf),
		"not a number step":      AtLeast(0).Every(nan),
		"step beyond the range":  Between(0, 1).Every(2),
		"step on a single value": Between(5, 5).Every(1),
		"empty range":            {},
	} {
		err := (&Command{Name: "app", Flags: []Flag{{Name: "x", Value: Value{Kind: Number, Range: r}}}}).Validate()
		if err == nil || !strings.Contains(err.Error(), "range") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
