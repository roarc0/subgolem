package segment

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Only remove known sound labels. Parentheses can also contain real dialogue.
var artifactRE = regexp.MustCompile(`(?i)(\[(blank_audio|music|applause|laughter|silence|inaudible)\]|\((blank_audio|music|applause|laughter|silence|inaudible)\)|[♪♫])`)

func Clean(segs []Segment) []Segment {
	out := make([]Segment, 0, len(segs))
	for _, s := range segs {
		words := strings.Fields(ShortenRuns(artifactRE.ReplaceAllString(s.Text, " ")))
		if len(words) == 0 {
			continue
		}
		s.Text = strings.Join(collapseRepeats(words), " ")
		out = append(out, s)
	}
	return out
}

// Collapse loops of three or more identical phrases, preserving any following
// dialogue. A single repetition is common in real speech.
func collapseRepeats(words []string) []string {
	var out []string
	for len(words) > 0 {
		keep, skip := 1, 1
		for size := 1; size <= len(words)/3; size++ {
			phrase := words[:size]
			end := size
			for end+size <= len(words) && slices.Equal(phrase, words[end:end+size]) {
				end += size
			}
			if end >= 3*size {
				keep, skip = size, end
				break
			}
		}
		out = append(out, words[:keep]...)
		words = words[skip:]
	}
	return out
}

// ShortenRuns keeps short exclamations but prevents a stuck decoder from
// flooding the next translation request with hundreds of identical letters.
func ShortenRuns(text string) string {
	letters := []rune(text)
	out := letters[:0]
	for len(letters) > 0 {
		// Also catch transliterations like "Shshsh..." from the English pass.
		count, width := 1, 1
		if unicode.IsLetter(letters[0]) || unicode.IsPunct(letters[0]) {
			for size := 1; size <= 4 && size*8 <= len(letters); size++ {
				unit := letters[:size]
				if slices.ContainsFunc(unit, unicode.IsSpace) {
					break
				}
				n := 1
				for (n+1)*size <= len(letters) && slices.Equal(unit, letters[n*size:(n+1)*size]) {
					n++
				}
				if n >= 8 {
					count, width = n, size
					break
				}
			}
		}
		out = append(out, letters[:min(count, 3)*width]...)
		letters = letters[count*width:]
	}
	return string(out)
}
