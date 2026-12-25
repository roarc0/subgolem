package models_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/roarc0/subgolem/internal/models"
)

func TestManager_ModelPath(t *testing.T) {
	m := models.NewManager(t.TempDir(), nil)
	got := m.ModelPath("large-v3")
	if filepath.Base(got) != "ggml-large-v3.bin" {
		t.Errorf("ModelPath(large-v3) = %q, want base ggml-large-v3.bin", got)
	}
}

func TestManager_ModelPath_Unknown(t *testing.T) {
	m := models.NewManager(t.TempDir(), nil)
	if m.ModelPath("nonexistent") != "" {
		t.Error("ModelPath for unknown model should return empty string")
	}
}

func TestManager_IsDownloaded(t *testing.T) {
	dir := t.TempDir()
	m := models.NewManager(dir, nil)

	if m.IsDownloaded("large-v3") {
		t.Error("expected false before file exists")
	}

	modelsDir := filepath.Join(dir, "models")
	os.MkdirAll(modelsDir, 0755)
	os.WriteFile(filepath.Join(modelsDir, "ggml-large-v3.bin"), []byte("dummy"), 0644)

	if !m.IsDownloaded("large-v3") {
		t.Error("expected true after file created")
	}
}

func TestManager_KnownModels(t *testing.T) {
	m := models.NewManager(t.TempDir(), nil)
	for _, name := range []string{"tiny", "base", "small", "medium", "large-v3"} {
		if m.ModelPath(name) == "" {
			t.Errorf("ModelPath(%q) = empty string, want a path", name)
		}
	}
}

func TestProfiles(t *testing.T) {
	m := models.NewManager(t.TempDir(), nil)
	seen := map[string]bool{}
	for _, p := range models.Profiles() {
		got, err := models.LookupProfile(p.Name)
		if err != nil || p != got || seen[p.Name] || m.ModelPath(p.Model) == "" {
			t.Fatalf("invalid profile %+v: %v", p, err)
		}
		if p.Name != "multilingual" && p.Language != "he" {
			t.Fatal(p)
		}
		seen[p.Name] = true
	}
	if _, err := models.LookupProfile("missing"); err == nil {
		t.Error("accepted unknown profile")
	}
}
