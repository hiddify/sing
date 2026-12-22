package format

import "testing"

// ToString makes the text of every log line and error: a type it does not list is printed, not a
// panic that ends the process.
func TestToStringOfUnknownTypes(t *testing.T) {
	type pair struct{ A, B int }
	for _, test := range []struct {
		value any
		text  string
	}{
		{[]string{"a", "b"}, "[a b]"},
		{pair{1, 2}, "{1 2}"},
		{map[string]int{"a": 1}, "map[a:1]"},
		{(*pair)(nil), "<nil>"},
		{[]byte(nil), "[]"},
	} {
		if text := ToString("value: ", test.value); text != "value: "+test.text {
			t.Errorf("%T: got %q", test.value, text)
		}
	}
}
