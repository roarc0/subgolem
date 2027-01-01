#!/bin/bash
set -e

MODEL_DIR="data/models"

echo "Force-updating all models..."

# Re-download whisper models (remove existing to force re-fetch)
echo "Clearing whisper models..."
find "$MODEL_DIR" -name 'ggml-*.bin' -delete 2>/dev/null || true
find "$MODEL_DIR" -name 'ivrit-ai' -type d -exec rm -rf {} + 2>/dev/null || true
find "$MODEL_DIR" -name 'shayptl' -type d -exec rm -rf {} + 2>/dev/null || true

# Re-download LLM model
echo "Clearing LLM model..."
rm -f "$MODEL_DIR"/Qwen*.gguf 2>/dev/null || true

# Re-download llama.cpp binary
echo "Clearing llama.cpp binary..."
rm -rf data/llama-bin/

echo "✓ Models cleared. Re-download with:"
echo "  just build          # whisper models download on first run"
echo "  just setup-llamacpp # LLM model + llama.cpp binary"
