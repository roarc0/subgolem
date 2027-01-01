whisper_version := "1.9.6"
whisper_url     := "https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v" + whisper_version + ".tar.gz"
whisper_src     := "data/whisper-src/whisper.cpp-" + whisper_version
whisper_build   := whisper_src / "build"
whisper_lib     := whisper_build / "src/libwhisper.a"

# Vulkan auto-detection
vulkan_ok := if `(command -v vulkaninfo >/dev/null 2>&1 && vulkaninfo >/dev/null 2>&1) && echo 1 || (ldconfig -p 2>/dev/null | grep -q libvulkan && echo 1) || echo 0` == "1" { "1" } else { "0" }

cmake_flags    := if vulkan_ok == "1" { "-DGGML_VULKAN=ON" } else { "" }
vulkan_ldflags := if vulkan_ok == "1" { "-L" + justfile_directory() / whisper_build / "ggml/src/ggml-vulkan" + " -lggml-vulkan -lvulkan" } else { "" }

cgo_cflags  := "-I" + justfile_directory() / whisper_src / "include" + " -I" + justfile_directory() / whisper_src / "ggml/include"
cgo_ldflags := "-L" + justfile_directory() / whisper_build / "/src" + " -L" + justfile_directory() / whisper_build / "/ggml/src" + " -L" + justfile_directory() / whisper_build / "/ggml/src/ggml-vulkan" + " -lwhisper -lggml -lggml-base -lggml-cpu " + vulkan_ldflags + " -lstdc++ -lm -fopenmp"

# LLM server config
llm_ctx_size := env("LLM_CTX_SIZE", "262144")
llm_device   := env("LLM_DEVICE", "Vulkan0")
llm_k_cache  := env("LLM_K_CACHE", "q8_0")
llm_v_cache  := env("LLM_V_CACHE", "q4_0")
llm_idle     := env("LLM_IDLE", "10")

# Default: show available recipes
default:
    @just --list

# Download whisper.cpp source, build C library, create go.work
setup: _whisper-lib _go-work

_whisper-src:
    #!/usr/bin/env bash
    if [ -d "{{whisper_src}}" ]; then exit 0; fi
    mkdir -p data/whisper-src
    curl -fL "{{whisper_url}}" -o "data/whisper-src/whisper.cpp-{{whisper_version}}.tar.gz"
    tar xzf "data/whisper-src/whisper.cpp-{{whisper_version}}.tar.gz" -C data/whisper-src/
    # In 1.8.4 generic_binary_head.glsl already includes rte.glsl for SET_ROWS.
    # Duplicate RoundingModeRTE declarations break validation with newer glslc.
    sed -i '/^#include "rte.glsl"$/c\#ifndef SET_ROWS\n#include "rte.glsl"\n#endif' \
        "{{whisper_src}}/ggml/src/ggml-vulkan/vulkan-shaders/copy_to_quant.comp"
    rm "data/whisper-src/whisper.cpp-{{whisper_version}}.tar.gz"

_whisper-lib: _whisper-src
    #!/usr/bin/env bash
    if [ -f "{{whisper_lib}}" ]; then exit 0; fi
    cmake -S "{{whisper_src}}" -B "{{whisper_build}}" \
        -DCMAKE_BUILD_TYPE=Release \
        -DBUILD_SHARED_LIBS=OFF \
        -DWHISPER_BUILD_TESTS=OFF \
        -DWHISPER_BUILD_EXAMPLES=OFF \
        {{cmake_flags}}
    cmake --build "{{whisper_build}}" -j$(nproc)

_go-work: _whisper-src
    #!/usr/bin/env bash
    if [ -f "go.work" ]; then exit 0; fi
    go work init . "{{whisper_src}}/bindings/go"

# Compile subgolem binary to bin/subgolem
build: setup
    mkdir -p bin
    CGO_CFLAGS="{{cgo_cflags}}" CGO_LDFLAGS="{{cgo_ldflags}}" \
    go build -o bin/subgolem ./cmd/subgolem/
    @echo "[subgolem] Binary: bin/subgolem"

# Force CPU-only build (no Vulkan), rebuilds whisper library
build-cpu: _whisper-src _go-work
    rm -rf "{{whisper_build}}"
    cmake -S "{{whisper_src}}" -B "{{whisper_build}}" \
        -DCMAKE_BUILD_TYPE=Release \
        -DBUILD_SHARED_LIBS=OFF \
        -DWHISPER_BUILD_TESTS=OFF \
        -DWHISPER_BUILD_EXAMPLES=OFF
    cmake --build "{{whisper_build}}" -j$(nproc)
    mkdir -p bin
    CGO_CFLAGS="{{cgo_cflags}}" \
    CGO_LDFLAGS="-L{{justfile_directory()}}/{{whisper_build}}/src -L{{justfile_directory()}}/{{whisper_build}}/ggml/src -L{{justfile_directory()}}/{{whisper_build}}/ggml/src/ggml-vulkan -lwhisper -lggml -lggml-base -lggml-cpu -lstdc++ -lm -fopenmp" \
    go build -o bin/subgolem ./cmd/subgolem/

# Run subgolem; pass args via: just run -- -i file.mp4
run *ARGS: setup
    CGO_CFLAGS="{{cgo_cflags}}" CGO_LDFLAGS="{{cgo_ldflags}}" \
    go run ./cmd/subgolem/ {{ARGS}}

# Run unit tests (does NOT require setup)
test:
    go test ./internal/segment/... ./internal/subtitle/... ./internal/refine/... \
            ./internal/models/... ./internal/audio/... -v

# Run native transcription tests with WHISPER_TEST_MODEL
test-whisper: setup
    CGO_CFLAGS="{{cgo_cflags}}" CGO_LDFLAGS="{{cgo_ldflags}}" \
    go test -v ./internal/transcribe/... ./cmd/subgolem/...

# Remove bin/ and whisper build artifacts (keeps data/models/)
clean:
    rm -rf bin/ "{{whisper_build}}"

# Remove everything including downloaded models and whisper source
clean-all:
    rm -rf bin/ data/models/ data/whisper-src/ data/llama-bin/ go.work go.work.sum

# Install Ollama and pull qwen2.5:7b
setup-ollama:
    ./scripts/setup-ollama.sh

# Download prebuilt llama.cpp Vulkan binary + Qwen3.5 9B GGUF model
setup-llamacpp:
    ./scripts/setup-llamacpp.sh

# Bump all Go dependencies
bump-go-deps:
    ./scripts/bump-go-deps.sh

# Bump whisper.cpp to latest release
bump-whisper:
    ./scripts/bump-whisper.sh

# Clear all models for re-download
bump-models:
    ./scripts/bump-models.sh

# Bump everything: Go deps, whisper, and models
bump-all: bump-go-deps bump-whisper bump-models

# Show environment status: versions, models, servers
env:
    #!/usr/bin/env bash
    echo "=== subgolem env ==="
    echo "go:       $(go version 2>/dev/null | cut -d' ' -f3 || echo 'not found')"
    echo "whisper:  {{whisper_version}}"
    echo "ollama:   $(ollama --version 2>/dev/null || echo 'not installed')"
    if command -v ollama &>/dev/null && curl -sf http://localhost:11434/v1/models &>/dev/null; then
        echo "  status: running"
        echo "  models: $(ollama list 2>/dev/null | tail -n +2 | awk '{print $1}' | paste -sd, -)"
    else
        echo "  status: stopped"
    fi
    if [ -f data/llama-bin/llama-server ]; then
        echo "llamacpp: installed"
        if curl -sf http://localhost:8081/v1/models &>/dev/null; then
            echo "  status: running on :8081"
        else
            echo "  status: stopped"
        fi
    else
        echo "llamacpp: not installed (run just setup-llamacpp)"
    fi
    echo "whisper lib: $([ -f {{whisper_lib}} ] && echo 'built' || echo 'not built (run just setup)')"

# Start llama.cpp server on :8081
llm-server:
    LD_LIBRARY_PATH={{justfile_directory()}}/data/llama-bin${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH} \
    data/llama-bin/llama-server \
        -m data/models/Qwen3.5-9B-Q4_K_M.gguf \
        --host 127.0.0.1 --port 8081 --device {{llm_device}} --gpu-layers all \
        --parallel 1 --ctx-size {{llm_ctx_size}} --flash-attn on --ubatch-size 128 \
        --cache-type-k {{llm_k_cache}} --cache-type-v {{llm_v_cache}} \
        --no-mmproj --reasoning off --no-context-shift --sleep-idle-seconds {{llm_idle}}
