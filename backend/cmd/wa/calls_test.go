package main

import "testing"

func TestCallsEnabled(t *testing.T) {
	cases := []struct {
		list, label string
		want        bool
	}{
		{"", "CS Utama", false},
		{"Cadangan", "CS Utama", false},
		{"Cadangan, cs utama", "CS Utama", true},
		{" , ", "", false},
	}
	for _, c := range cases {
		if got := callsEnabled(c.list, c.label); got != c.want {
			t.Errorf("callsEnabled(%q, %q) = %v, want %v", c.list, c.label, got, c.want)
		}
	}
}
