package transcribe

import (
	"context"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ggerganov/whisper.cpp/bindings/go/pkg/whisper"
	"github.com/roarc0/subgolem/internal/audio"
	"github.com/roarc0/subgolem/internal/segment"
)

func TestWhisperSpeechAndSilence(t *testing.T) {
	model := os.Getenv("WHISPER_TEST_MODEL")
	if model == "" {
		t.Skip("set WHISPER_TEST_MODEL to an absolute multilingual model path")
	}
	vad := os.Getenv("WHISPER_TEST_VAD")
	w, err := NewWhisperTranscriber(model, WhisperConfig{VADModel: vad, TimingModel: vad})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	samples, err := filepath.Glob("../../data/whisper-src/whisper.cpp-*/samples/jfk.wav")
	if err != nil || len(samples) == 0 {
		t.Fatal("missing whisper.cpp speech sample")
	}
	ctx := context.Background()
	pcm := filepath.Join(t.TempDir(), "test.pcm")
	if err := audio.NewExtractor(false).Extract(ctx, samples[0], pcm, nil); err != nil {
		t.Fatal(err)
	}
	segs, lang, err := w.Transcribe(ctx, pcm, "auto", false, nil)
	if err != nil || lang != "en" || len(segs) == 0 {
		t.Fatalf("speech: %v %q %v", segs, lang, err)
	}
	if vad != "" && len(w.Speech) == 0 {
		t.Fatal("missing speech timestamps")
	}
	if err := os.WriteFile(pcm, make([]byte, 16000*4*10), 0600); err != nil {
		t.Fatal(err)
	}
	segs, _, err = w.Transcribe(ctx, pcm, "auto", false, nil)
	if err != nil || len(segs) != 0 || len(w.Speech) != 0 {
		t.Fatalf("silence: %v %v", segs, err)
	}
}

type testModel struct {
	whisper.Model
	ctx *testContext
}

func (m testModel) NewContext() (whisper.Context, error) { return m.ctx, nil }

type testContext struct {
	whisper.Context
	language   string
	processed  []string
	pending    bool
	historyOff bool
}

func (c *testContext) SetMaxContext(n int)           { c.historyOff = n == 0 }
func (*testContext) IsMultilingual() bool            { return true }
func (*testContext) SetThreads(uint)                 {}
func (*testContext) SetTranslate(bool)               {}
func (*testContext) SetTemperatureFallback(float32)  {}
func (*testContext) DetectedLanguage() string        { return "he" }
func (c *testContext) SetLanguage(lang string) error { c.language = lang; return nil }
func (c *testContext) Process(_ []float32, _ whisper.EncoderBeginCallback, _ whisper.SegmentCallback, _ whisper.ProgressCallback) error {
	c.processed = append(c.processed, c.language)
	c.pending = true
	return nil
}
func (c *testContext) NextSegment() (whisper.Segment, error) {
	if !c.pending {
		return whisper.Segment{}, io.EOF
	}
	c.pending = false
	return whisper.Segment{Text: "שלום", End: time.Second}, nil
}

func TestAutoLanguageAcrossChunks(t *testing.T) {
	ctx := &testContext{language: "en"}
	w := WhisperTranscriber{model: testModel{ctx: ctx}, cfg: WhisperConfig{ChunkSizeSec: 1, DisableHistory: true}}
	pcm := filepath.Join(t.TempDir(), "three.pcm")
	// The first second is digital silence, even though the decoder emits text.
	data := make([]byte, 3*16000*4)
	for _, offset := range []int{16000 * 4, 32000 * 4} {
		binary.LittleEndian.PutUint32(data[offset:], math.Float32bits(0.01))
	}
	if err := os.WriteFile(pcm, data, 0600); err != nil {
		t.Fatal(err)
	}
	segs, lang, err := w.Transcribe(context.Background(), pcm, "auto", false, nil)
	if err != nil || lang != "he" || !ctx.historyOff || !slices.Equal(ctx.processed, []string{"auto", "auto", "he"}) {
		t.Fatalf("languages %q, detected %q: %v", ctx.processed, lang, err)
	}
	if len(segs) != 2 || segs[0].Start != time.Second || segs[1].End != 3*time.Second {
		t.Fatal(segs)
	}
}

func TestRecoverLoops(t *testing.T) {
	ctx := &testContext{language: "he"}
	w := WhisperTranscriber{model: testModel{ctx: ctx}}
	samples := make([]float32, 33*sampleRate)
	for i := range samples {
		samples[i] = 0.1
	}
	in := []segment.Segment{{Start: 0, End: time.Second, Text: "before"}, {Start: 2 * time.Second, End: 32 * time.Second, Text: "אהההההההההההההההההההההההההההההה"}, {Start: 32 * time.Second, End: 33 * time.Second, Text: "after"}}
	got, err := w.recoverLoops(context.Background(), samples, in, "he", false)
	if err != nil || len(got) != 4 || got[0] != in[0] || got[3] != in[2] || got[1].Start != 2*time.Second || got[2].Start != 17*time.Second || !ctx.historyOff {
		t.Fatalf("%v %v", got, err)
	}
}

func TestIsolateSound(t *testing.T) {
	ctx := &testContext{language: "he"}
	w := WhisperTranscriber{model: testModel{ctx: ctx}, cfg: WhisperConfig{DisableHistory: true}}
	samples := make([]float32, 16*sampleRate)
	for i := range samples {
		samples[i] = 0.1
	}
	s := segment.Segment{Start: time.Second, End: 16 * time.Second, Text: "אההההההההההההההההה"}
	got, err := w.isolateSound(context.Background(), samples, s, "he", false)
	if err != nil || len(got) != 3 || got[0].Text != "אההה" || got[0].End != 3*time.Second || got[1].Start != 3*time.Second || got[2].Start != 9*time.Second || len(ctx.processed) != 2 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestRepeatedCaptions(t *testing.T) {
	var segs []segment.Segment
	for i := 0; i < 5; i++ {
		start := time.Duration(i) * time.Second
		segs = append(segs, segment.Segment{Start: start, End: start + time.Second, Text: "Repeated fragment"})
	}
	if repeatedSpan(segs) != 5 || repeatedSpan(segs[:3]) != 0 {
		t.Fatal("incorrect run length")
	}
	segs[2].Start += time.Second
	if repeatedSpan(segs) != 0 {
		t.Fatal("counted a reprise after a gap")
	}
}
