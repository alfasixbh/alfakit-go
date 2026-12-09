package alfakit

import "testing"

func TestStripTags(t *testing.T) {
	cases := map[string]string{
		"<p>Hello <strong>world</strong></p>":       "Hello world",
		"  <p>a</p><!-- note --><br/>b  ":           "ab",
		`<a href="x>y" title='1 > 0'>link</a> text`: "link text",
		"no tags &amp; entities":                    "no tags &amp; entities",
		"":                                          "",
	}
	for in, want := range cases {
		if got := StripTags(in); got != want {
			t.Errorf("StripTags(%q) = %q, want %q", in, got, want)
		}
	}
}
