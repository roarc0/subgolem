# subgolem

Local transcription and English subtitle refinement.

Generate polished English SRT subtitles quickly and privately using local [whisper.cpp](https://github.com/ggml-org/whisper.cpp) models and LLM refinement pass.

## Key Features

- **Local-First**: Transcription and refinement occur entirely on your machine.
- **Vulkan Accelerated**: Auto-detects GPU support for both Whisper and LLMs.
- **Translation**: Uses the source transcript for context across short translation batches.
- **HF Integration**: Supports dynamic model downloading from Hugging Face.

## Requirements

- Go 1.25.4+
- CMake 3.16+
- FFmpeg (must be on `$PATH`)
- (Optional) Vulkan SDK for GPU acceleration

## Setup

```sh
make setup   # downloads whisper.cpp source and builds the static library
make build   # produces bin/subgolem
```

---

## 5-Step Pipeline

1. **Extracting audio**: FFmpeg extracts 16 kHz mono audio with optional loudness normalization and high-pass filtering.
2. **Downloading whisper model**: Efficiently manages local model storage and Hugging Face pulls.
3. **Transcribing**: Multi-threaded local inference via `whisper.cpp`.
4. **Writing subtitles**: Initial output of original language transcription.
5. **Translating and refining**: Translate the source cues to English while preserving IDs and timestamps.

---

## Usage

```sh
bin/subgolem -i video.mkv
```

### Model profiles

```sh
bin/subgolem --list-profiles
bin/subgolem --profile hebrew -i video.mkv
bin/subgolem --profile hebrew-turbo -i video.mkv
```

| Profile | Whisper model | Language |
|---|---|---|
| `hebrew` | [ivrit.ai Large V3](https://huggingface.co/ivrit-ai/whisper-large-v3-ggml), repository default | Hebrew |
| `hebrew-turbo` | [ivrit.ai Large V3 Turbo](https://huggingface.co/ivrit-ai/whisper-large-v3-turbo-ggml), smaller decoder | Hebrew |
| `hebrew-turbo-q8` | [Community Turbo Q8](https://huggingface.co/shayptl/ivrit-whisper-large-v3-turbo-ggml-q8), quantized for lower memory use | Hebrew |
| `multilingual` | [Whisper Large V3](https://huggingface.co/ggerganov/whisper.cpp) | Automatic |

Models download on first use. The [ivrit.ai model card](https://huggingface.co/ivrit-ai/whisper-large-v3)
recommends explicitly selecting Hebrew. Profiles set only the model and language.
Explicit CLI model and language flags override the CLI profile, which takes precedence
over YAML settings. YAML model and language keys override YAML profile defaults.

### Options

| Flag | Default | Description |
|------|---------|-------------|
| `-i` | — | Input video or audio file (required) |
| `-o` | `<input>.srt` | Output SRT file |
| `--model` | `large-v3` | Model name or Hugging Face key (e.g. `ivrit-ai/whisper-large-v3-ggml`) |
| `--language` | `auto` | Source language code (e.g. `he`, `en`) or `auto` |
| `--data-dir` | `data` | Directory for models and temp files |

The default `--translator auto` follows `llm_refine.enabled`. Use `--translator none`
for source transcription only or `--translator openai` to force the configured
OpenAI-compatible backend. To test direct speech-to-English translation with
a multilingual model, use `--profile multilingual --language he --translator whisper`.
This writes one English SRT without calling the LLM.

### Subtitle timing

With the Silero file at `vad_model`, the app checks each cue against the original
audio and moves early starts to 80 ms before detected speech. This works even
with `vad: false`, which keeps the full audio for Whisper. Without the file,
only reading time is adjusted. The supplied config disables merging to preserve
individual dialogue starts.

The default display limit is six seconds. Short lines get at least 1.4 seconds
when the next cue allows it. Use `--max-duration 5s` to change the limit or
`--max-duration 0` to disable both timing adjustments.

### Diagnosing invented dialogue

Compare the source `video.srt` with the English `video_fixed.srt` at the same timestamp.
If the source already contains the error, check the audio and language first.
For Hebrew recordings, use `--language he` to avoid guessing from the opening audio.
The supplied config sets `no_history: true` so decoding a new audio window
does not reuse text that got stuck repeating in the last one. This also disables
the initial prompt. Use `--no-history=false` to condition on earlier words or
supply source-language vocabulary with `--prompt`.

By default, Whisper handles its own audio windows. A positive `--chunk-size`
forces cuts at exact intervals in seconds, potentially mid-word. With chunking
enabled, automatic detection locks to the first retained cue's language.
The separate `llm_refine.chunk_size` counts subtitle cues per translation request.

For long pauses or background noise, try Silero voice detection after `make setup`:

```sh
mkdir -p data/models
sh data/whisper-src/whisper.cpp-1.8.4/models/download-vad-model.sh silero-v6.2.0 data/models
bin/subgolem -i video.mkv --language he --vad --vad-model data/models/ggml-silero-v6.2.0.bin
```

Check quiet dialogue with and without VAD. Use `--clean=false` if intentional
repetitions are removed. Cleanup collapses three or more identical phrases within a cue.
When a character loop or four consecutive identical cues span at least four seconds, the app
retranscribes just that span once in windows of up to 15 seconds. The retry
uses the original audio without VAD or text history. For a persistent loop
of at least six seconds, it keeps two seconds for the initial sound and
decodes the remaining halves independently. These boundaries are estimates.

If only the English file contains errors, focus on the translation model.
Custom translation prompts should describe meaning and style. Remove old
instructions to output SRT, merge cues or adjust timestamps. The app requests
a JSON schema and checks cue IDs, counts and suspicious repetition. Invalid
batches are retried in smaller groups down to a single cue. A rejected
response leaves the source SRT available. These checks cannot verify meaning.

---

## Configuration (`config.yaml`)

```yaml
profile: hebrew
no_history: true
data_dir: data

# Transcriber settings
beam_size: 0
chunk_size: 0
prompt: ""
clean: true
vad: false
max_duration: 6s
merge_gap: 0s
vad_model: data/models/ggml-silero-v6.2.0.bin

# LLM Refinement & Translation
llm_refine:
  enabled: true
  backend: "llamacpp"   # 'ollama' or 'llamacpp'
  
  context_bytes: 240000
  chunk_size: 16
  # Custom prompt support with dynamic language detection
  prompt: "Translate from {{.SourceLang}} to natural, idiomatic English. Preserve meaning and fix grammar..."

# Custom HF Model Mapping
whisper_models:
  ivrit-ai/whisper-large-v3-ggml: "https://huggingface.co/ivrit-ai/whisper-large-v3-ggml/resolve/main/ggml-model.bin"
```

---

## LLM Refinement Setup

The refinement pass requires a local OpenAI-compatible API with JSON schema support.

### Option A: llama.cpp (Recommended for Vulkan/GPU)
Run the included setup script:
```sh
scripts/setup-llamacpp.sh
make llm-server
```

### RX 6750 XT configuration

The server runs [Qwen3.5 9B](https://huggingface.co/unsloth/Qwen3.5-9B-GGUF)
in text-only mode on Vulkan0 with one 262,144-token slot. Flash Attention,
8-bit keys and 4-bit values keep memory within the 12 GiB card's budget.
After ten idle seconds the server releases the model so Whisper can use the GPU.
When both programs share a GPU, let the server enter sleep before starting
transcription. The next translation request wakes it. Change device or reduce
memory usage with `make llm-server LLM_DEVICE=Vulkan0 LLM_CTX_SIZE=65536`.

The app includes up to `llm_refine.context_bytes` bytes of source dialogue per
request. The byte limit is conservative for multilingual text. If the transcript
exceeds the limit, a moving window retains whole cues around the current batch.
Earlier translations are never reused as input. Each response still targets only
16 cues by default. For a smaller server reduce the reference budget as well,
for example `--context-bytes 48000` for 65,536 tokens, or zero to omit it.
Whisper uses audio only. It has its own decoder context independent of llama.cpp.

### Option B: Ollama
Ensure Ollama is running, set `backend: "ollama"`, and adjust `context_bytes` to fit its context limit.

---

## Maintenance

```sh
make clean      # removes binaries and builds
make clean-all  # removes everything including downloaded models
make test       # runs core logic tests
```
