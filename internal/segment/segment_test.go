package segment

import (
	"testing"
	"time"
)

func TestHebrewCueLengths(t *testing.T) {
	segs := []Segment{{0, 2 * time.Second, "שלום"}, {2 * time.Second, 4500 * time.Millisecond, "world"}}
	merged := Merge(segs, time.Second, 10)
	if len(merged) != 1 || merged[0].Text != "שלום world" {
		t.Fatal(merged)
	}
	if got := Split(merged, 10); len(got) != 1 {
		t.Fatal(got)
	}
	got := Split(merged, 5)
	if len(got) != 2 || got[0] != segs[0] || got[1] != segs[1] {
		t.Fatal(got)
	}
}

func TestCleanPreservesDialogue(t *testing.T) {
	got := Clean([]Segment{{Text: "[Music]"}, {Text: "♪ Thank you. Thank you. Thank you. Let's go."}, {Text: "(Really?) No, no."}, {Text: "Please wait. Please wait. Come back!"}})
	if len(got) != 3 || got[0].Text != "Thank you. Let's go." || got[1].Text != "(Really?) No, no." || got[2].Text != "Please wait. Please wait. Come back!" {
		t.Fatal(got)
	}
}

func TestShortenRuns(t *testing.T) {
	for input, want := range map[string]string{
		"Shshshshshshshshshsh!":  "Shshshsh!",
		"שששששששששששששששש! מה?":  "ששש! מה?",
		"ahhhhhhhhhhhhh... okay": "ahhh... okay",
		"1000000000":             "1000000000",
		"Nooo!":                  "Nooo!",
	} {
		if got := ShortenRuns(input); got != want {
			t.Errorf("%q => %q, want %q", input, got, want)
		}
	}
}

func TestMergeAvoidsLongCues(t *testing.T) {
	in := []Segment{{0, 4 * time.Second, "Hello."}, {4 * time.Second, 9 * time.Second, "Goodbye."}}
	if got := Merge(in, time.Second, 80); len(got) != 2 {
		t.Fatal(got)
	}
}
