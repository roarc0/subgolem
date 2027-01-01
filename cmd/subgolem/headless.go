package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/roarc0/subgolem/internal/audio"
	"github.com/roarc0/subgolem/internal/models"
	"github.com/roarc0/subgolem/internal/refine"
	"github.com/roarc0/subgolem/internal/segment"
	"github.com/roarc0/subgolem/internal/subtitle"
	"github.com/roarc0/subgolem/internal/transcribe"
)

func runHeadless(cfg PipelineConfig) error {
	mgr := models.NewManager(cfg.DataDir, cfg.WhisperModels)

	// 1. Extract audio
	fmt.Fprintf(os.Stderr, "[1/5] Extracting audio...\n")
	tmpDir := filepath.Join(cfg.DataDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return err
	}
	pcmPath := filepath.Join(tmpDir, "audio.pcm")
	ctx := context.Background()
	err := audio.NewExtractor(cfg.AudioFilter).Extract(ctx, cfg.InputPath, pcmPath, func(done, total time.Duration) {
		if total > 0 {
			fmt.Fprintf(os.Stderr, "\r  %.0f%%", float64(done)/float64(total)*100)
		}
	})
	if err != nil {
		return fmt.Errorf("extract: %w", err)
	}
	fmt.Fprintln(os.Stderr)

	// 2. Download model
	fmt.Fprintf(os.Stderr, "[2/5] Downloading model %s...\n", cfg.ModelName)
	err = mgr.EnsureDownloaded(ctx, cfg.ModelName, func(done, total int64) {
		if total > 0 {
			fmt.Fprintf(os.Stderr, "\r  %.1f / %.1f MB", float64(done)/1024/1024, float64(total)/1024/1024)
		}
	})
	if err != nil {
		return fmt.Errorf("download model: %w", err)
	}
	fmt.Fprintln(os.Stderr)

	// 3. Transcribe
	fmt.Fprintf(os.Stderr, "[3/5] Transcribing...\n")
	t, err := transcribe.NewWhisperTranscriber(mgr.ModelPath(cfg.ModelName), transcribe.WhisperConfig{
		BeamSize: cfg.BeamSize, VADModel: cfg.VADModel, TimingModel: cfg.TimingModel, Prompt: cfg.Prompt,
		ChunkSizeSec: cfg.ChunkSize, DisableHistory: cfg.DisableHistory,
	})
	if err != nil {
		return fmt.Errorf("init transcriber: %w", err)
	}
	defer t.Close()

	segs, detectedLang, err := t.Transcribe(ctx, pcmPath, cfg.Lang, cfg.DirectEnglish, func(pct float32, chunk, total int) {
		fmt.Fprintf(os.Stderr, "\r  %.0f%% (chunk %d/%d)", pct*100, chunk, total)
	})
	if err != nil {
		return fmt.Errorf("transcribe: %w", err)
	}
	fmt.Fprintln(os.Stderr)

	if cfg.Clean {
		segs = segment.Clean(segs)
	}
	segment.AlignSpeech(segs, t.Speech)
	if cfg.MergeGap > 0 {
		segs = segment.Merge(segs, cfg.MergeGap, cfg.MergeChars)
	}
	if cfg.SplitChars > 0 {
		segs = segment.Split(segs, cfg.SplitChars)
	}
	segment.AdjustDuration(segs, cfg.MaxDuration)
	if cfg.FixOverlaps {
		segs = segment.FixOverlaps(segs)
	}

	// 4. Write subtitles
	srcPath := cfg.OutputPath
	if cfg.RefinerEnabled {
		ext := filepath.Ext(cfg.OutputPath)
		srcPath = strings.TrimSuffix(cfg.OutputPath, ext) + "." + detectedLang + ext
	}
	fmt.Fprintf(os.Stderr, "[4/5] Writing subtitles → %s\n", srcPath)
	if err := subtitle.WriteSRT(srcPath, segs); err != nil {
		return fmt.Errorf("write srt: %w", err)
	}

	// 5. Refine
	if !cfg.RefinerEnabled {
		fmt.Fprintf(os.Stderr, "[5/5] Skipped (translation disabled)\n")
		return nil
	}

	baseURL, apiKey, model := cfg.RefinerBaseURL, cfg.RefinerAPIKey, cfg.RefinerModel
	if !llmReachable(baseURL) {
		if _, err := exec.LookPath("ollama"); err == nil {
			if !llmReachable("http://localhost:11434/v1") {
				fmt.Fprintf(os.Stderr, "[5/5] Starting ollama...\n")
				cmd := exec.Command("ollama", "serve")
				detachProcess(cmd)
				cmd.Start() //nolint:errcheck
				for i := 0; i < 20; i++ {
					time.Sleep(500 * time.Millisecond)
					if llmReachable("http://localhost:11434/v1") {
						break
					}
				}
			}
			if llmReachable("http://localhost:11434/v1") {
				baseURL = "http://localhost:11434/v1"
				apiKey = "ollama"
				if model == "" || strings.HasSuffix(model, ".gguf") {
					model = "qwen2.5:7b"
				}
				pull := exec.Command("ollama", "pull", model)
				pull.Run() //nolint:errcheck
			} else {
				fmt.Fprintf(os.Stderr, "[5/5] Skipped: no LLM server available\n")
				return nil
			}
		} else {
			fmt.Fprintf(os.Stderr, "[5/5] Skipped: LLM server not reachable at %s\n", baseURL)
			return nil
		}
	}

	fmt.Fprintf(os.Stderr, "[5/5] Translating with %s...\n", model)
	rCfg := refine.RefineConfig{
		BaseURL:      baseURL,
		APIKey:       apiKey,
		Model:        model,
		Prompt:       cfg.RefinerPrompt,
		SourceLang:   detectedLang,
		ContextBytes: cfg.ContextBytes,
		Chunk:        cfg.RefinerChunk,
		OnProgress: func(chunk, total int) {
			fmt.Fprintf(os.Stderr, "\r  chunk %d/%d", chunk, total)
		},
	}
	r := refine.NewLlmRefiner(rCfg)
	refined, err := r.Refine(ctx, segs)
	if err != nil {
		return fmt.Errorf("refine: %w", err)
	}
	fmt.Fprintln(os.Stderr)

	if err := subtitle.WriteSRT(cfg.OutputPath, refined); err != nil {
		return fmt.Errorf("write refined srt: %w", err)
	}
	fmt.Fprintf(os.Stderr, "✓ %s\n✓ %s\n", srcPath, cfg.OutputPath)
	return nil
}

// keep http import used
var _ = http.StatusOK
