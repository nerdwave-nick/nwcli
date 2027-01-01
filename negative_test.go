package nwcli

import (
	"reflect"
	"testing"
)

func TestNegativeNumbersAreOperands(t *testing.T) {
	c := &Command{Name: "app", Flags: []Flag{{Name: "quiet", Short: "q", Switch: true}}, Commands: []*Command{
		{Name: "set", Operands: Operands{Usage: "NAME VALUE", Max: 2, Value: Value{Kind: Dynamic, Completer: "values"}}},
		{Name: "level", Operands: Operands{Usage: "N", Max: 1}, Flags: []Flag{{Name: "fast", Short: "6", Switch: true}}},
		{Name: "stop"},
	}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ argv, want []string }{
		{[]string{"set", "x", "-63"}, []string{"x", "-63"}},
		{[]string{"set", "-q", "x", "-.5", "--quiet=false"}, nil},
		{[]string{"set", "x", "-0.5", "-q"}, []string{"x", "-0.5"}},
		{[]string{"set", "x", "--", "-63"}, []string{"x", "-63"}},
		{[]string{"set", "-1e3", "-7"}, []string{"-1e3", "-7"}},
		{[]string{"level", "-5"}, []string{"-5"}},
		{[]string{"set", "x", "-13th"}, []string{"x", "-13th"}},
		{[]string{"set", "x", "-63dB"}, []string{"x", "-63dB"}}, // for the program to judge
		{[]string{"level", "-6"}, nil},                          // a flag of that name wins
	} {
		p, err := c.Parse(tc.argv)
		if tc.want == nil {
			if err == nil && len(p.Operands) != 0 {
				t.Errorf("%q: %+v", tc.argv, p)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(p.Operands, tc.want) {
			t.Errorf("%q: %+v, %v", tc.argv, p, err)
		}
	}
	for _, argv := range [][]string{{"set", "x", "-inf"}, {"set", "x", "-z"}, {"stop", "-5"}, {"-5"}} {
		if _, err := c.Parse(argv); err == nil {
			t.Errorf("%q passed", argv)
		}
	}
	var seen Context
	values := map[string]Completer{"values": func(ctx Context) ([]Candidate, Directive) {
		seen = ctx
		return []Candidate{{"-90", "lowest"}, {"0", "highest"}}, NoFiles
	}}
	if got, _ := c.Complete([]string{"set", "x", "-9"}, values); len(got) != 2 || seen.Prefix != "-9" {
		t.Errorf("completing -9: %+v, %+v", got, seen)
	}
	if got, _ := c.Complete([]string{"set", "-3", ""}, values); len(got) != 2 || !reflect.DeepEqual(seen.Operands, []string{"-3"}) {
		t.Errorf("after -3: %+v, %+v", got, seen)
	}
}
