#!/bin/bash
set -e

MODEL_DIR="data/models"
BIN_DIR="data/llama-bin"
MODEL_FILE="Qwen3.5-9B-Q4_K_M.gguf"
MODEL_URL="https://huggingface.co/unsloth/Qwen3.5-9B-GGUF/resolve/main/${MODEL_FILE}"
SERVER_PORT=8080

echo "================================================="
echo "🦙 Setting up llama.cpp (prebuilt Vulkan) + Qwen3.5-9B"
echo "================================================="

# 1. Fetch the latest llama.cpp release tag from GitHub
echo "Looking up latest llama.cpp release..."
LATEST=$(curl -fsSL "https://api.github.com/repos/ggml-org/llama.cpp/releases/latest" \
    | grep '"tag_name"' | head -1 | sed 's/.*"tag_name": *"\(.*\)".*/\1/')
# Stable tags may publish only a pointer to the binary release.
if [[ "$LATEST" == v* ]]; then
    LATEST=$(curl -fsSL "https://github.com/ggml-org/llama.cpp/releases/download/$LATEST/nightly-tag.txt")
fi
echo "Binary release: $LATEST"

# 2. Download the prebuilt Linux + Vulkan binary bundle
mkdir -p "$BIN_DIR"
ARCHIVE="llama-${LATEST}-bin-ubuntu-vulkan-x64.tar.gz"
ARCHIVE_URL="https://github.com/ggml-org/llama.cpp/releases/download/${LATEST}/${ARCHIVE}"

if [ ! -f "$BIN_DIR/llama-server" ]; then
    echo "Downloading prebuilt binary: $ARCHIVE ..."
    curl -fL --progress-bar "$ARCHIVE_URL" -o "$BIN_DIR/$ARCHIVE"
    # Extract everything — the bundle includes shared libs (.so) the binary links against
    tar -xzf "$BIN_DIR/$ARCHIVE" -C "$BIN_DIR/" --strip-components=1
    chmod +x "$BIN_DIR/llama-server"
    rm "$BIN_DIR/$ARCHIVE"
    echo "✓ llama-server ready at $BIN_DIR/llama-server"
else
    echo "✓ llama-server already present."
fi

# 3. Download the GGUF model if missing
mkdir -p "$MODEL_DIR"
if [ "$(head -c 4 "$MODEL_DIR/$MODEL_FILE" 2>/dev/null)" != GGUF ]; then
    echo "Downloading $MODEL_FILE..."
    curl -fL --retry 2 --progress-bar "$MODEL_URL" -o "$MODEL_DIR/$MODEL_FILE.part"
    test "$(head -c 4 "$MODEL_DIR/$MODEL_FILE.part")" = GGUF
    mv "$MODEL_DIR/$MODEL_FILE.part" "$MODEL_DIR/$MODEL_FILE"
fi

# 4. Switch config.yaml to llamacpp backend
CONFIG_FILE="config.yaml"
if [ -f "$CONFIG_FILE" ]; then
    sed -i 's/backend: *"ollama"/backend: "llamacpp"/' "$CONFIG_FILE"
    echo "✓ config.yaml: backend set to llamacpp"
fi

echo ""
echo "================================================="
echo "🎉 Setup complete! Start the server with:"
echo ""
echo "  make llm-server"
echo ""
echo "Then run: ./bin/subgolem -i <your_video.mp4>"
echo "================================================="
