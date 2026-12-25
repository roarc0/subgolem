package refine

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/roarc0/subgolem/internal/segment"
	"github.com/sashabaranov/go-openai"
)

type fakeClient struct{ reply, finish string }

func (f fakeClient) CreateChatCompletion(context.Context, openai.ChatCompletionRequest) (openai.ChatCompletionResponse, error) {
	return openai.ChatCompletionResponse{Choices: []openai.ChatCompletionChoice{{FinishReason: openai.FinishReason(f.finish), Message: openai.ChatCompletionMessage{Content: f.reply}}}}, nil
}

func TestRefine(t *testing.T) {
	for _, tc := range []struct {
		name, reply, finish string
		valid               bool
	}{
		{"valid", `[{"id":1,"text":"Hello"},{"id":2,"text":"World"}]`, "stop", true},
		{"missing", `[{"id":1,"text":"Hello"}]`, "stop", false},
		{"reordered", `[{"id":2,"text":"Hello"},{"id":1,"text":"World"}]`, "stop", false},
		{"extra", `[{"id":1,"text":"Hello"},{"id":2,"text":"World"},{"id":3,"text":"Subscribe"}]`, "stop", false},
		{"truncated", `[{"id":1,"text":"Hello"},{"id":2,"text":"World"}]`, "length", false},
		{"commentary", "Here is the translation", "stop", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewLlmRefiner(RefineConfig{SourceLang: "he"})
			r.client = fakeClient{tc.reply, tc.finish}
			in := []segment.Segment{{Text: "שלום", End: time.Second}, {Text: "עולם", Start: time.Second, End: 2 * time.Second}}
			got, err := r.Refine(context.Background(), in)
			if !tc.valid {
				if err == nil {
					t.Fatal("accepted invalid output")
				}
				return
			}
			if err != nil || len(got) != 2 || got[0].Text != "Hello" || got[1].Text != "World" || got[1].Start != time.Second || in[0].Text != "שלום" {
				t.Fatal(got, err)
			}
		})
	}
}

type retryClient struct{ requests [][]cue }

func (f *retryClient) CreateChatCompletion(ctx context.Context, req openai.ChatCompletionRequest) (openai.ChatCompletionResponse, error) {
	if req.ResponseFormat == nil || req.ResponseFormat.JSONSchema == nil {
		return openai.ChatCompletionResponse{}, fmt.Errorf("missing response schema")
	}
	var batch []cue
	if err := json.Unmarshal([]byte(req.Messages[1].Content), &batch); err != nil {
		return openai.ChatCompletionResponse{}, err
	}
	f.requests = append(f.requests, batch)
	if len(batch) > 1 {
		return fakeClient{"", "length"}.CreateChatCompletion(ctx, req)
	}
	return fakeClient{fmt.Sprintf(`[{"id":%d,"text":"OK"}]`, batch[0].ID), "stop"}.CreateChatCompletion(ctx, req)
}

func TestRetryPreservesGlobalIDs(t *testing.T) {
	client := &retryClient{}
	r := NewLlmRefiner(RefineConfig{Chunk: 2})
	r.client = client
	in := []segment.Segment{{Text: "שששששששששש"}, {Text: "ב"}, {Text: "ג", Start: time.Second}}
	got, err := r.Refine(context.Background(), in)
	if err != nil || len(got) != 3 || got[2].Start != time.Second || got[2].Text != "OK" {
		t.Fatalf("%v %v", got, err)
	}
	if len(client.requests) != 4 || client.requests[0][0].Text != "ששש" || client.requests[2][0].ID != 2 || client.requests[3][0].ID != 3 {
		t.Fatal(client.requests)
	}
}

func TestRejectRepeatedTranslations(t *testing.T) {
	reply := fakeClient{`[{"id":1,"text":"Same"},{"id":2,"text":"Same"},{"id":3,"text":"Same"}]`, "stop"}
	resp, _ := reply.CreateChatCompletion(context.Background(), openai.ChatCompletionRequest{})
	if _, err := validateResponse(resp, []cue{{1, "א"}, {2, "ב"}, {3, "ג"}}); err == nil {
		t.Error("accepted repeated translation")
	}
	if _, err := validateResponse(resp, []cue{{1, "א"}, {2, "א"}, {3, "א"}}); err != nil {
		t.Error(err)
	}
}
