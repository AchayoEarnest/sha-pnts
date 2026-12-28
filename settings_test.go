package main

import "testing"

func TestSettings(t *testing.T) {
	if !(settings{}).valid() || !(settings{"0712345678", "4"}).valid() {
		t.Error("valid settings rejected")
	}
	for _, bad := range []settings{{"123", ""}, {"", "0"}, {"", "100"}, {"", "x"}} {
		if bad.valid() {
			t.Errorf("accepted %+v", bad)
		}
	}
}
