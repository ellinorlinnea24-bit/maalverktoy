package main

import "testing"

func TestSvenskaTydingText(t *testing.T) {
	for _, c := range []struct {
		t    svenskaTyding
		want string
	}{
		{svenskaTyding{Definition: "en gva", DefinitionFull: "en gva om djur",
			Addition: "om djur"}, "en gva; om djur"},
		{svenskaTyding{DefinitionFull: "<i>en</i> gva"}, "en gva"},
		{svenskaTyding{Definition: "en gva"}, "en gva"},
		{svenskaTyding{}, ""},
	} {
		if got := c.t.text(); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}
