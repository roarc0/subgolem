package main

import (
	"testing"

	"github.com/spf13/viper"
)

func TestProfileSelection(t *testing.T) {
	for _, tc := range []struct {
		name            string
		flags           []string
		model, language string
	}{
		{"config", nil, "custom", "fr"},
		{"cli profile", []string{"--profile", "hebrew-turbo"}, "ivrit-ai/whisper-large-v3-turbo-ggml", "he"},
		{"cli language", []string{"--profile", "multilingual", "--language", "es"}, "large-v3", "es"},
		{"cli model", []string{"--profile", "hebrew", "--model", "tiny"}, "tiny", "he"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			cmd := newRootCmd()
			viper.SetDefault("model", "custom")
			viper.SetDefault("language", "fr")
			viper.SetDefault("profile", "hebrew")
			if err := cmd.ParseFlags(tc.flags); err != nil {
				t.Fatal(err)
			}
			model, lang, err := resolveProfile(cmd)
			if err != nil || model != tc.model || lang != tc.language {
				t.Fatalf("got %q %q %v", model, lang, err)
			}
		})
	}
}
