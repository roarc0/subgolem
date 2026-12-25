package models

import "fmt"

// Profile couples a whisper.cpp model to its recommended source language.
type Profile struct {
	Name, Model, Language string
}

var profiles = []Profile{
	{"hebrew", "ivrit-ai/whisper-large-v3-ggml", "he"},
	{"hebrew-turbo", "ivrit-ai/whisper-large-v3-turbo-ggml", "he"},
	{"hebrew-turbo-q8", "shayptl/ivrit-whisper-large-v3-turbo-ggml-q8", "he"},
	{"multilingual", "large-v3", "auto"},
}

var profileURLs = map[string]string{
	"ivrit-ai/whisper-large-v3-ggml":               "https://huggingface.co/ivrit-ai/whisper-large-v3-ggml/resolve/main/ggml-model.bin",
	"ivrit-ai/whisper-large-v3-turbo-ggml":         "https://huggingface.co/ivrit-ai/whisper-large-v3-turbo-ggml/resolve/main/ggml-model.bin",
	"shayptl/ivrit-whisper-large-v3-turbo-ggml-q8": "https://huggingface.co/shayptl/ivrit-whisper-large-v3-turbo-ggml-q8/resolve/main/ggml-ivrit-turbo-q8_0.bin",
}

func Profiles() []Profile { return append([]Profile(nil), profiles...) }

func LookupProfile(name string) (Profile, error) {
	for _, p := range profiles {
		if name == p.Name {
			return p, nil
		}
	}
	return Profile{}, fmt.Errorf("unknown profile %q (see --list-profiles)", name)
}
