package segment

import (
	"time"
	"unicode"
)

// Span is an interval of speech on the original audio timeline.
type Span struct{ Start, End time.Duration }

// AlignSpeech runs before merging and splitting so leading silence cannot
// become part of a proportional split or hide a pause between two lines.
func AlignSpeech(segs []Segment, speech []Span) {
	for i, s := range segs {
		for len(speech) > 0 && speech[0].End <= s.Start {
			speech = speech[1:]
		}
		if i+1 < len(segs) {
			s.End = min(s.End, segs[i+1].Start)
		}
		onset := speechOnset(s, speech)
		segs[i].Start = max(s.Start, onset-80*time.Millisecond)
	}
}

// AdjustDuration gives short lines reading time without advancing their start.
// Both language tracks inherit the same cue boundaries.
func AdjustDuration(segs []Segment, limit time.Duration) {
	if limit <= 0 {
		return
	}
	for i := range segs {
		s := &segs[i]
		target := readingTime(s.Text)
		duration := min(limit, target+time.Second, max(target, s.End-s.Start+350*time.Millisecond))
		end := s.Start + duration
		if i+1 < len(segs) {
			next := &segs[i+1]
			// A very short reply can borrow a fraction of a second from a
			// longer following line, provided that line still has time to read.
			if gap := next.Start - s.Start; gap > 0 && gap < time.Second+minSegmentGap {
				nextEnd := next.End
				if i+2 < len(segs) {
					nextEnd = min(nextEnd, segs[i+2].Start)
				}
				spare := nextEnd - next.Start - min(3*time.Second, readingTime(next.Text))
				next.Start += max(0, min(time.Second+minSegmentGap-gap, 450*time.Millisecond, spare, duration-gap))
			}
			end = min(end, next.Start-minSegmentGap)
		}
		s.End = max(s.Start+time.Millisecond, end)
	}
}

// Keep the first meaningful utterance. A short tail crossing the cue
// boundary can belong to the previous speaker.
func speechOnset(s Segment, speech []Span) time.Duration {
	var first Span
	for _, span := range speech {
		if span.Start >= s.End {
			break
		}
		a, b := max(span.Start, s.Start), min(span.End, s.End)
		if b <= a {
			continue
		}
		if first.End == 0 {
			first = Span{a, b}
			if span.Start >= s.Start || b-a > 550*time.Millisecond {
				return a
			}
			continue
		}
		if a-first.End >= 450*time.Millisecond && b-a > first.End-first.Start {
			return a
		}
		return first.Start
	}
	return max(s.Start, first.Start)
}

func readingTime(text string) time.Duration {
	chars := 0
	for _, r := range text {
		// Ignore invisible direction marks and combining marks.
		if !unicode.Is(unicode.Cf, r) && !unicode.IsMark(r) {
			chars++
		}
	}
	return max(1400*time.Millisecond, 600*time.Millisecond+time.Duration(chars)*time.Second/12)
}
