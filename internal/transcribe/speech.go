package transcribe

/*
#include <stdlib.h>
#include <whisper.h>
*/
import "C"

import (
	"fmt"
	"time"
	"unsafe"

	"github.com/roarc0/subgolem/internal/segment"
)

// DetectSpeech measures the original timeline without removing audio from
// Whisper's input. whisper.cpp returns Silero timestamps in centiseconds.
func DetectSpeech(samples []float32, modelPath string) ([]segment.Span, error) {
	if len(samples) == 0 || modelPath == "" {
		return nil, nil
	}
	path := C.CString(modelPath)
	defer C.free(unsafe.Pointer(path))
	cfg := C.whisper_vad_default_context_params()
	cfg.use_gpu = false
	cfg.n_threads = 1
	ctx := C.whisper_vad_init_from_file_with_params(path, cfg)
	if ctx == nil {
		return nil, fmt.Errorf("load speech timing model %q", modelPath)
	}
	defer C.whisper_vad_free(ctx)
	params := C.whisper_vad_default_params()
	params.min_silence_duration_ms = 250
	regions := C.whisper_vad_segments_from_samples(ctx, params, (*C.float)(unsafe.Pointer(&samples[0])), C.int(len(samples)))
	if regions == nil {
		return nil, fmt.Errorf("detect speech for subtitle timing")
	}
	defer C.whisper_vad_free_segments(regions)
	n := C.whisper_vad_segments_n_segments(regions)
	spans := make([]segment.Span, n)
	for i := range spans {
		spans[i] = segment.Span{
			Start: time.Duration(C.whisper_vad_segments_get_segment_t0(regions, C.int(i))) * 10 * time.Millisecond,
			End:   time.Duration(C.whisper_vad_segments_get_segment_t1(regions, C.int(i))) * 10 * time.Millisecond,
		}
	}
	return spans, nil
}
