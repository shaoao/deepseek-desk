package main

import "testing"

func TestNormalizeWebToken(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"eyJhbGciOiJIUzI1NiJ9.abc.def", "eyJhbGciOiJIUzI1NiJ9.abc.def"},
		{`  abc.def.ghi  `, "abc.def.ghi"},
		{`"abc.def.ghi"`, "abc.def.ghi"},
		{`{"value":"abc.def.ghi"}`, "abc.def.ghi"},
		{`{"token":"abc.def.ghi"}`, "abc.def.ghi"},
		{`{"data":"abc.def.ghi"}`, "abc.def.ghi"},
		{"null", ""},
		{"", ""},
		{`{"other":"x"}`, ""},
	}
	for _, c := range cases {
		if got := normalizeWebToken(c.in); got != c.want {
			t.Errorf("normalizeWebToken(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
