package segment

import (
	"testing"
	"time"
)

func TestAlignSpeech(t *testing.T) {
	const ms = time.Millisecond
	segs := []Segment{{260 * ms, 12159 * ms, "How many bags?"}, {12160 * ms, 15619 * ms, "Next line"}, {16 * time.Second, 18 * time.Second, "Quiet"}}
	AlignSpeech(segs, []Span{{11390 * ms, 12320 * ms}, {13060 * ms, 14460 * ms}})
	if segs[0].Start != 11310*ms || segs[1].Start != 12980*ms || segs[2].Start != 16*time.Second {
		t.Fatal(segs)
	}
}

func TestAlignSpeechRetainsFirstUtterance(t *testing.T) {
	segs := []Segment{{0, 8 * time.Second, "First. Second."}}
	AlignSpeech(segs, []Span{{time.Second, 1400 * time.Millisecond}, {3 * time.Second, 8 * time.Second}})
	if segs[0].Start != 920*time.Millisecond {
		t.Fatal(segs)
	}
}

func TestReadingTime(t *testing.T) {
	if readingTime("שלום עולם שלום") != readingTime("\u200fשָׁלוֹם עולם שלום") {
		t.Fatal("counted invisible marks")
	}
	segs := []Segment{{0, 14 * time.Second, "Hi"}, {15 * time.Second, 30 * time.Second, "A fairly long sentence would stay visible for longer than a short greeting."}, {31 * time.Second, 32 * time.Second, "OK"}}
	AlignSpeech(segs, nil)
	AdjustDuration(segs, 0)
	if segs[0].Start != 0 || segs[0].End != 14*time.Second {
		t.Fatal(segs)
	}
	AdjustDuration(segs, 6*time.Second)
	if segs[0].End != 2400*time.Millisecond || segs[1].End != 21*time.Second || segs[2].End != 32400*time.Millisecond {
		t.Fatal(segs)
	}
}

func TestShortReplies(t *testing.T) {
	segs := []Segment{{0, 400 * time.Millisecond, "What?"}, {600 * time.Millisecond, 4 * time.Second, "Hello"}, {4 * time.Second, 4500 * time.Millisecond, "One"}, {4500 * time.Millisecond, 5 * time.Second, "Two"}}
	AdjustDuration(segs, 6*time.Second)
	if segs[0].End != time.Second || segs[2].End >= segs[3].Start || segs[3].Start != 4500*time.Millisecond {
		t.Fatal(segs)
	}
	for i := 1; i < len(segs); i++ {
		if segs[i-1].End >= segs[i].Start {
			t.Fatal(segs)
		}
	}
}
