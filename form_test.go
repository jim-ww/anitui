package main

import "testing"

func TestFormRating(t *testing.T) {
	for value, ok := range map[string]bool{"": true, "8.5": true, "-1": false, "NaN": false, "Inf": false} {
		f := newForm(Anime{Title: "X"}, true)
		f.inputs[FieldRating].set(value)
		if _, err := f.build(); (err == nil) != ok {
			t.Errorf("rating %q: err = %v, want ok = %v", value, err, ok)
		}
	}
}
