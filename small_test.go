package main

import "testing"

// One of something is said in the singular.
func TestOneOfSomething(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{haveOf(1, 1, "episode"), "1 of 1 episode"},
		{haveOf(1, 8, "episode"), "1 of 8 episodes"},
		{haveOf(0, 0, "book"), "0 of 0 books"},
		{waitText(0), "1 second"},
		{waitText(1), "1 second"},
		{waitText(30), "30 seconds"},
		{waitText(90), "2 minutes"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
