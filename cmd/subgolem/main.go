package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/roarc0/subgolem/internal/models"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var videoExts = map[string]bool{
	".mp4": true, ".mkv": true, ".avi": true, ".mov": true,
	".wmv": true, ".flv": true, ".webm": true, ".m4v": true,
	".mp3": true, ".wav": true, ".flac": true, ".ogg": true,
	".m4a": true, ".aac": true,
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	var cfgFile string

	cmd := &cobra.Command{
		Use:          "subgolem -i <input> [-i <input2>] [-o <output.srt>]",
		Short:        "Generate English SRT subtitles from non-English video",
		Long:         "subgolem transcribes and translates video audio to English SRT subtitles using a local whisper.cpp model.",
		RunE:         run,
		SilenceUsage: true,
		Args:         cobra.ArbitraryArgs,
	}

	cobra.OnInitialize(func() { initConfig(cfgFile) })

	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: ./config.yaml)")
	cmd.Flags().StringArrayP("input", "i", nil, "input video/audio file or directory (repeatable)")
	cmd.Flags().StringP("output", "o", "", "output SRT file (only valid for single input)")
	cmd.Flags().Bool("list-profiles", false, "show model profiles and local download status")
	cmd.Flags().String("profile", "", "transcription profile (see --list-profiles)")
	cmd.Flags().String("model", "large-v3", "whisper model: tiny|base|small|medium|large-v3")
	cmd.Flags().String("language", "auto", "source language code (e.g. 'he') or 'auto'")
	cmd.Flags().String("translator", "auto", "auto uses llm_refine.enabled, whisper translates directly, openai uses the configured LLM, none keeps source only")
	cmd.Flags().Int("context-bytes", 0, "maximum bytes of source transcript for translation context (0 disables)")
	cmd.Flags().Bool("gpu", true, "enable Vulkan GPU acceleration")
	cmd.Flags().String("data-dir", "data", "directory for models and temp files")
	cmd.Flags().Bool("audio-filter", true, "apply loudness normalisation and speech bandpass filter (FFmpeg)")
	cmd.Flags().Int("beam-size", 0, "whisper beam search width (0 = use whisper internal default)")
	cmd.Flags().Bool("no-history", false, "disable Whisper text history between decoding windows (also disables initial prompt)")
	cmd.Flags().Int("chunk-size", 0, "size of transcription chunks in seconds (0 = disabled)")
	cmd.Flags().Bool("vad", false, "enable voice activity detection — requires --vad-model path")
	cmd.Flags().String("vad-model", "", "path to a whisper.cpp Silero VAD model")
	cmd.Flags().String("prompt", "", "initial prompt to guide whisper (e.g. domain vocabulary)")
	cmd.Flags().Bool("clean", true, "strip whisper hallucination artifacts ([Music], ♪, etc.)")
	cmd.Flags().Duration("max-duration", 6*time.Second, "adjust cue timing and cap display duration (0 keeps original timing)")
	cmd.Flags().Duration("merge-gap", 1*time.Second, "merge segments closer than this gap (0 = disabled)")
	cmd.Flags().Int("merge-chars", 80, "max characters per merged segment")
	cmd.Flags().Int("split-chars", 80, "split segments longer than this (0 = disabled)")
	cmd.Flags().Bool("fix-overlaps", true, "trim segments whose end time overlaps the next segment")

	viper.BindPFlag("profile", cmd.Flags().Lookup("profile"))
	viper.BindPFlag("model", cmd.Flags().Lookup("model"))
	viper.BindPFlag("language", cmd.Flags().Lookup("language"))
	viper.BindPFlag("llm_refine.context_bytes", cmd.Flags().Lookup("context-bytes"))
	viper.BindPFlag("translator", cmd.Flags().Lookup("translator"))
	viper.BindPFlag("gpu", cmd.Flags().Lookup("gpu"))
	viper.BindPFlag("data_dir", cmd.Flags().Lookup("data-dir"))
	viper.BindPFlag("audio_filter", cmd.Flags().Lookup("audio-filter"))
	viper.BindPFlag("beam_size", cmd.Flags().Lookup("beam-size"))
	viper.BindPFlag("no_history", cmd.Flags().Lookup("no-history"))
	viper.BindPFlag("chunk_size", cmd.Flags().Lookup("chunk-size"))
	viper.BindPFlag("vad", cmd.Flags().Lookup("vad"))
	viper.BindPFlag("vad_model", cmd.Flags().Lookup("vad-model"))
	viper.BindPFlag("prompt", cmd.Flags().Lookup("prompt"))
	viper.BindPFlag("clean", cmd.Flags().Lookup("clean"))
	viper.BindPFlag("max_duration", cmd.Flags().Lookup("max-duration"))
	viper.BindPFlag("merge_gap", cmd.Flags().Lookup("merge-gap"))
	viper.BindPFlag("merge_chars", cmd.Flags().Lookup("merge-chars"))
	viper.BindPFlag("split_chars", cmd.Flags().Lookup("split-chars"))
	viper.BindPFlag("fix_overlaps", cmd.Flags().Lookup("fix-overlaps"))

	return cmd
}

// muteCLibOutput redirects stdout and stderr fds to /dev/null for the duration
// of the TUI so that C library diagnostics (whisper, ggml) don't corrupt the display.
// bubbletea owns its own terminal handle (via /dev/tty) so the TUI is unaffected.
func muteCLibOutput() func() {
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return func() {}
	}
	null := int(devNull.Fd())

	savedOut, errOut := syscall.Dup(1)
	savedErr, errErr := syscall.Dup(2)

	if errOut == nil {
		syscall.Dup2(null, 1) //nolint:errcheck
	}
	if errErr == nil {
		syscall.Dup2(null, 2) //nolint:errcheck
	}
	devNull.Close()

	return func() {
		if errOut == nil {
			syscall.Dup2(savedOut, 1) //nolint:errcheck
			syscall.Close(savedOut)
		}
		if errErr == nil {
			syscall.Dup2(savedErr, 2) //nolint:errcheck
			syscall.Close(savedErr)
		}
	}
}

func initConfig(cfgFile string) {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		viper.SetConfigName("config")
		viper.SetConfigType("yaml")
		viper.AddConfigPath(".")
	}
	viper.SetEnvPrefix("SUBGOLEM")
	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	_ = viper.ReadInConfig()
}

// A CLI profile supersedes YAML model/language, while explicit flags win.
func resolveProfile(cmd *cobra.Command) (string, string, error) {
	model, lang := viper.GetString("model"), viper.GetString("language")
	if name := viper.GetString("profile"); name != "" {
		p, err := models.LookupProfile(name)
		if err != nil {
			return "", "", err
		}
		if !cmd.Flags().Changed("model") && (cmd.Flags().Changed("profile") || !viper.IsSet("model")) {
			model = p.Model
		}
		if !cmd.Flags().Changed("language") && (cmd.Flags().Changed("profile") || !viper.IsSet("language")) {
			lang = p.Language
		}
	}

	return model, lang, nil
}

func run(cmd *cobra.Command, args []string) error {
	if list, _ := cmd.Flags().GetBool("list-profiles"); list {
		mgr := models.NewManager(viper.GetString("data_dir"), viper.GetStringMapString("whisper_models"))
		fmt.Fprintf(cmd.OutOrStdout(), "%-18s %-5s %-45s %s\n", "PROFILE", "LANG", "MODEL", "STATUS")
		for _, p := range models.Profiles() {
			status := "download on first use"
			if mgr.IsDownloaded(p.Model) {
				status = "installed"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-18s %-5s %-45s %s\n", p.Name, p.Language, p.Model, status)
		}
		return nil
	}
	model, lang, err := resolveProfile(cmd)
	if err != nil {
		return err
	}

	// Collect inputs from -i flags and positional args.
	flagInputs, _ := cmd.Flags().GetStringArray("input")
	inputs := append(flagInputs, args...)

	if len(inputs) == 0 {
		return fmt.Errorf("input required — use -i <file|dir> or pass paths as arguments")
	}

	// Expand directories and validate files.
	var files []string
	for _, p := range inputs {
		info, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("input not found: %s", p)
		}
		if info.IsDir() {
			expanded, err := expandDir(p)
			if err != nil {
				return err
			}
			if len(expanded) == 0 {
				return fmt.Errorf("no supported video/audio files found in %s", p)
			}
			files = append(files, expanded...)
		} else {
			files = append(files, p)
		}
	}

	outputPath, _ := cmd.Flags().GetString("output")
	if outputPath != "" && len(files) > 1 {
		return fmt.Errorf("-o is only valid for a single input file")
	}

	translator := viper.GetString("translator")
	refineEnabled := viper.GetBool("llm_refine.enabled")
	switch translator {
	case "auto":
	case "openai":
		refineEnabled = true
	case "whisper", "none":
		refineEnabled = false
	default:
		return fmt.Errorf("unknown translator %q (use auto, whisper, openai or none)", translator)
	}
	if translator == "whisper" && (strings.HasPrefix(model, "ivrit-ai/") || strings.HasPrefix(model, "shayptl/ivrit-")) {
		return fmt.Errorf("for direct speech translation use --profile multilingual --language he --translator whisper")
	}
	// ── LLM refiner backend resolution ──────────────────────────────────────
	// Each backend has sensible defaults; explicit config fields override them.
	type backendDefaults struct{ url, key, model string }
	backendPresets := map[string]backendDefaults{
		"ollama":   {url: "http://localhost:11434/v1", key: "ollama", model: "qwen2.5:7b"},
		"llamacpp": {url: "http://localhost:8080/v1", key: "none", model: "Qwen3.5-9B-Q4_K_M.gguf"},
	}
	refinerBackend := viper.GetString("llm_refine.backend")
	if refinerBackend == "" {
		refinerBackend = "ollama"
	}
	preset, ok := backendPresets[refinerBackend]
	if !ok && refineEnabled {
		return fmt.Errorf("unknown llm_refine.backend %q — valid: ollama, llamacpp", refinerBackend)
	}
	refinerURL := viper.GetString("llm_refine.base_url")
	if refinerURL == "" {
		refinerURL = preset.url
	}
	refinerKey := viper.GetString("llm_refine.api_key")
	if refinerKey == "" {
		refinerKey = preset.key
	}
	refinerModel := viper.GetString("llm_refine.model")
	if refinerModel == "" {
		refinerModel = preset.model
	}

	maxDuration := viper.GetDuration("max_duration")
	if maxDuration < 0 {
		return fmt.Errorf("--max-duration must be positive or zero")
	}
	var vadModel, timingModel string
	path := viper.GetString("vad_model")
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		if maxDuration > 0 {
			timingModel = path
		}
		if viper.GetBool("vad") {
			vadModel = path
		}
	} else if viper.GetBool("vad") {
		return fmt.Errorf("--vad requires a valid Silero file via --vad-model or vad_model, got %q", path)
	}

	for i, inputPath := range files {
		out := outputPath
		if out == "" {
			ext := filepath.Ext(inputPath)
			out = strings.TrimSuffix(inputPath, ext) + ".srt"
		}

		cfg := PipelineConfig{
			InputPath:      inputPath,
			OutputPath:     out,
			ModelName:      model,
			Lang:           lang,
			DataDir:        viper.GetString("data_dir"),
			AudioFilter:    viper.GetBool("audio_filter"),
			BeamSize:       viper.GetInt("beam_size"),
			ChunkSize:      viper.GetInt("chunk_size"),
			DisableHistory: viper.GetBool("no_history"),
			VADModel:       vadModel,
			TimingModel:    timingModel,
			MaxDuration:    maxDuration,
			Prompt:         viper.GetString("prompt"),
			Clean:          viper.GetBool("clean"),
			MergeGap:       viper.GetDuration("merge_gap"),
			MergeChars:     viper.GetInt("merge_chars"),
			SplitChars:     viper.GetInt("split_chars"),
			FixOverlaps:    viper.GetBool("fix_overlaps"),
			FileIndex:      i + 1,
			FileCount:      len(files),
			RefinerEnabled: refineEnabled,
			DirectEnglish:  translator == "whisper",
			ContextBytes:   viper.GetInt("llm_refine.context_bytes"),
			RefinerBaseURL: refinerURL,
			RefinerAPIKey:  refinerKey,
			RefinerModel:   refinerModel,
			RefinerChunk:   viper.GetInt("llm_refine.chunk_size"),
			RefinerPrompt:  viper.GetString("llm_refine.prompt"),
			WhisperModels:  viper.GetStringMapString("whisper_models"),
		}

		tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err != nil {
			return fmt.Errorf("open tty: %w", err)
		}
		// Package-level styles already hold a pointer to the existing default renderer,
		// so replacing it with SetDefaultRenderer has no effect on them.
		// Instead, mutate the existing renderer's color profile in-place by detecting
		// capabilities from /dev/tty before stdout/stderr are redirected to /dev/null.
		ttyOut := termenv.NewOutput(tty)
		lipgloss.SetColorProfile(ttyOut.ColorProfile())
		lipgloss.SetHasDarkBackground(ttyOut.HasDarkBackground())

		restoreFds := muteCLibOutput()
		p := tea.NewProgram(newTUIModel(cfg),
			tea.WithAltScreen(),
			tea.WithInput(tty),
			tea.WithOutput(tty),
		)
		finalModel, err := p.Run()
		restoreFds()
		tty.Close()
		if err != nil {
			return fmt.Errorf("TUI error: %w", err)
		}

		if m, ok := finalModel.(tuiModel); ok {
			for _, s := range m.steps {
				if s.err != nil {
					return fmt.Errorf("%s: %w", filepath.Base(inputPath), s.err)
				}
			}
		}
	}
	return nil
}

// expandDir returns all supported video/audio files in dir (non-recursive).
func expandDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read directory %s: %w", dir, err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files, nil
}
