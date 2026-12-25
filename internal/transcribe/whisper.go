package transcribe

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ggerganov/whisper.cpp/bindings/go/pkg/whisper"

	"github.com/roarc0/subgolem/internal/segment"
)

// WhisperConfig controls audio windowing and decoder conditioning.
type WhisperConfig struct {
	BeamSize       int
	VADModel       string
	TimingModel    string
	Prompt         string
	ChunkSizeSec   int
	DisableHistory bool
}

// WhisperTranscriber transcribes audio using a local whisper.cpp model.
type WhisperTranscriber struct {
	model  whisper.Model
	cfg    WhisperConfig
	Speech []segment.Span
}

// muteStderr redirects fd 2 to /dev/null and returns a restore function.
// This silences C-library output (whisper_model_load etc.) that bypasses Go's os.Stderr.
func muteStderr() func() {
	savedFd, err := syscall.Dup(2)
	if err != nil {
		return func() {}
	}
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		syscall.Close(savedFd)
		return func() {}
	}
	if err := syscall.Dup2(int(devNull.Fd()), 2); err != nil {
		syscall.Close(savedFd)
		devNull.Close()
		return func() {}
	}
	return func() {
		syscall.Dup2(savedFd, 2) //nolint:errcheck
		syscall.Close(savedFd)
		devNull.Close()
	}
}

// NewWhisperTranscriber loads the model at modelPath.
func NewWhisperTranscriber(modelPath string, cfg WhisperConfig) (*WhisperTranscriber, error) {
	restore := muteStderr()
	m, err := whisper.New(modelPath)
	restore()
	if err != nil {
		return nil, fmt.Errorf("load whisper model %s: %w", modelPath, err)
	}
	return &WhisperTranscriber{model: m, cfg: cfg}, nil
}

// Close releases model resources.
func (w *WhisperTranscriber) Close() error {
	return w.model.Close()
}

// Transcribe processes the f32le PCM file at pcmPath.
// lang: BCP-47 language code ("he", "en", …) or "auto" for detection.
// translate: when true, whisper natively outputs English regardless of source language.
// onProgress is called with a value in [0,1] as transcription advances, along with chunk status; pass nil to silence it.
func (w *WhisperTranscriber) Transcribe(parent context.Context, pcmPath string, lang string, translate bool, onProgress func(float32, int, int)) ([]segment.Segment, string, error) {
	samples, err := readF32LE(pcmPath)
	if err != nil {
		return nil, "", fmt.Errorf("read PCM: %w", err)
	}

	restore := muteStderr()
	defer restore()
	w.Speech, err = DetectSpeech(samples, w.cfg.TimingModel)
	if err != nil {
		return nil, "", err
	}
	segs, detected, err := w.decode(parent, samples, lang, translate, onProgress)
	if err != nil {
		return nil, "", err
	}
	recovered, err := w.recoverLoops(parent, samples, segs, detected, translate)
	return recovered, detected, err
}

const sampleRate = 16000

// Decode all primary windows before retrying. Process replaces the native
// segment buffer, so starting a retry while reading it loses subsequent cues.
func (w *WhisperTranscriber) decode(parent context.Context, samples []float32, lang string, translate bool, onProgress func(float32, int, int)) ([]segment.Segment, string, error) {
	ctx, err := w.model.NewContext()
	if err != nil {
		return nil, "", fmt.Errorf("new whisper context: %w", err)
	}

	ctx.SetThreads(uint(runtime.NumCPU()))
	if w.cfg.BeamSize > 0 {
		ctx.SetBeamSize(w.cfg.BeamSize)
	}
	// Keep native temperature fallback so Whisper can retry low-entropy loops.
	if w.cfg.DisableHistory {
		ctx.SetMaxContext(0)
	}
	if w.cfg.VADModel != "" {
		ctx.SetVADModelPath(w.cfg.VADModel)
		ctx.SetVAD(true)
	}
	if !w.cfg.DisableHistory && w.cfg.Prompt != "" {
		ctx.SetInitialPrompt(w.cfg.Prompt)
	}

	if lang == "" {
		lang = "auto"
	}
	// The native default is English. Auto detection must be requested explicitly.
	if ctx.IsMultilingual() || (lang != "auto" && lang != "en") {
		if err := ctx.SetLanguage(lang); err != nil {
			return nil, "", fmt.Errorf("set language %q: %w", lang, err)
		}
	}
	ctx.SetTranslate(translate)

	var allSegs []segment.Segment
	totalSamples := len(samples)

	maxSeqSecs := w.cfg.ChunkSizeSec
	if maxSeqSecs <= 0 {
		maxSeqSecs = (totalSamples / sampleRate) + 1
	}
	blockSize := maxSeqSecs * sampleRate

	totalChunks := (totalSamples + blockSize - 1) / blockSize

	detectedLang := lang
	for start := 0; start < totalSamples; start += blockSize {
		if err := parent.Err(); err != nil {
			return nil, "", err
		}
		end := start + blockSize
		if end > totalSamples {
			end = totalSamples
		}

		currentChunk := (start / blockSize) + 1
		chunk := samples[start:end]

		var progressCb whisper.ProgressCallback
		if onProgress != nil {
			progressCb = func(pct int) {
				// map chunk percentage to global progress
				globalPct := (float32(start) + (float32(pct)/100.0)*float32(end-start)) / float32(totalSamples)
				onProgress(globalPct, currentChunk, totalChunks)
			}
		}

		err = ctx.Process(chunk, nil, nil, progressCb)
		if err != nil {
			return nil, "", fmt.Errorf("whisper process chunk %d: %w", start/blockSize, err)
		}

		timeOffsetMilli := int64(start) * 1000 / int64(sampleRate)
		timeOffset := time.Duration(timeOffsetMilli) * time.Millisecond

		for {
			s, err := ctx.NextSegment()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, "", fmt.Errorf("next segment: %w", err)
			}
			// Whisper can emit text beyond the audio or over pure digital silence.
			s.Start = max(0, s.Start)
			s.End = min(s.End, time.Duration(len(chunk))*time.Second/sampleRate)
			if s.End <= s.Start || strings.TrimSpace(s.Text) == "" {
				continue
			}
			first, last := s.Start*sampleRate/time.Second, s.End*sampleRate/time.Second
			if !slices.ContainsFunc(chunk[first:last], func(sample float32) bool { return sample != 0 }) {
				continue
			}
			if detectedLang == "auto" {
				detectedLang = ctx.DetectedLanguage()
				// Keep the same source language for subsequent chunks and the translator.
				if ctx.IsMultilingual() {
					if err := ctx.SetLanguage(detectedLang); err != nil {
						return nil, "", fmt.Errorf("set detected language %q: %w", detectedLang, err)
					}
				}
			}
			allSegs = append(allSegs, segment.Segment{
				Start: s.Start + timeOffset,
				End:   s.End + timeOffset,
				Text:  strings.TrimSpace(s.Text),
			})
		}
	}
	return allSegs, detectedLang, nil
}

// repeatedSpan identifies long character loops and continuous runs of identical
// captions. A single repeated reply or a later reprise is not enough evidence.
func repeatedSpan(segs []segment.Segment) int {
	first := segs[0]
	if first.End-first.Start >= 4*time.Second && segment.ShortenRuns(first.Text) != first.Text {
		return 1
	}
	n := 1
	for n < len(segs) && segs[n].Start-segs[n-1].End <= 500*time.Millisecond && strings.EqualFold(segs[n].Text, first.Text) {
		n++
	}
	if n >= 4 && segs[n-1].End-first.Start >= 4*time.Second {
		return n
	}
	return 0
}

// Retry suspicious audio once. A second bounded fallback handles sustained sounds.
func (w *WhisperTranscriber) recoverLoops(parent context.Context, samples []float32, segs []segment.Segment, lang string, translate bool) ([]segment.Segment, error) {
	retry := WhisperTranscriber{model: w.model, cfg: WhisperConfig{DisableHistory: true, ChunkSizeSec: 15}}
	var out []segment.Segment
	for len(segs) > 0 {
		s := segs[0]
		n := repeatedSpan(segs)
		if n == 0 {
			out = append(out, s)
			segs = segs[1:]
			continue
		}
		s.End = segs[n-1].End
		original := segs[:n]
		segs = segs[n:]
		first, last := s.Start*sampleRate/time.Second, s.End*sampleRate/time.Second
		recovered, _, err := retry.decode(parent, samples[first:last], lang, translate, nil)
		if err != nil {
			return nil, fmt.Errorf("retry repeated text at %s: %w", s.Start, err)
		}
		if len(recovered) == 0 {
			out = append(out, original...)
			continue
		}
		for _, cue := range recovered {
			cue.Start += s.Start
			cue.End += s.Start
			if cue.End-cue.Start >= 6*time.Second && segment.ShortenRuns(cue.Text) != cue.Text {
				parts, err := retry.isolateSound(parent, samples, cue, lang, translate)
				if err != nil {
					return nil, fmt.Errorf("isolate repeated sound at %s: %w", cue.Start, err)
				}
				out = append(out, parts...)
			} else {
				out = append(out, cue)
			}
		}
	}
	return out, nil
}

// A sustained opening sound can trigger the same loop even after a reset.
// Keep its first two seconds, then try the remaining audio in two independent
// windows. This is the last attempt and never calls recoverLoops.
func (w *WhisperTranscriber) isolateSound(parent context.Context, samples []float32, s segment.Segment, lang string, translate bool) ([]segment.Segment, error) {
	start := s.Start + 2*time.Second
	mid := start + ((s.End - start) / 2).Truncate(time.Second)
	out := []segment.Segment{{Start: s.Start, End: start, Text: segment.ShortenRuns(s.Text)}}
	for _, end := range []time.Duration{mid, s.End} {
		cues, _, err := w.decode(parent, samples[start*sampleRate/time.Second:end*sampleRate/time.Second], lang, translate, nil)
		if err != nil {
			return nil, err
		}
		for _, cue := range cues {
			if segment.ShortenRuns(cue.Text) != cue.Text {
				continue
			}
			cue.Start += start
			cue.End += start
			out = append(out, cue)
		}
		start = end
	}
	return out, nil
}

// readF32LE reads a raw 32-bit float little-endian PCM file into float32 samples.
// This is the format FFmpeg produces with -f f32le.
func readF32LE(path string) ([]float32, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data)%4 != 0 {
		return nil, fmt.Errorf("invalid PCM data: length %d is not a multiple of 4", len(data))
	}
	samples := make([]float32, len(data)/4)
	for i := range samples {
		bits := binary.LittleEndian.Uint32(data[i*4 : i*4+4])
		samples[i] = math.Float32frombits(bits)
	}
	return samples, nil
}
