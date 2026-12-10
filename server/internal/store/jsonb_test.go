package store

import "testing"

func TestJSONBSafe(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{`{"a":"plain"}`, `{"a":"plain"}`},
		{`{"a":"x\u0000y"}`, `{"a":"xy"}`},
		{`{"a":"x\\u0000y"}`, `{"a":"x\\u0000y"}`}, // escaped text, not a NUL
		{`{"a":"x\\\u0000y"}`, `{"a":"x\\y"}`},     // escaped backslash, then a NUL
		{`{"a":"\u0000\u0000"}`, `{"a":""}`},
	}
	for _, c := range cases {
		if got := string(jsonbSafe([]byte(c.in))); got != c.want {
			t.Errorf("jsonbSafe(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
