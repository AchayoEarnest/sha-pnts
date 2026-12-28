package main

import "testing"

func TestExtraFields(t *testing.T) {
	if p := (extraFields{DateOfBirth: "1990-05-01", Gender: "FEMALE", KinPhone: "0712345678"}).problem(); p != "" {
		t.Error("valid details rejected:", p)
	}
	for _, bad := range []extraFields{{DateOfBirth: "2999-01-01"}, {DateOfBirth: "x"}, {Gender: "?"}, {AltPhone: "123"}} {
		if bad.problem() == "" {
			t.Errorf("accepted %+v", bad)
		}
	}
}
