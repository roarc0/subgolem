package refine

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/roarc0/subgolem/internal/segment"
	"github.com/sashabaranov/go-openai"
)

func TestContextWindows(t *testing.T) {
	segs := []segment.Segment{{Text: "אא"}, {Text: "בב"}, {Text: "גג"}, {Text: "דד"}, {Text: "הה"}}
	for _, tc := range []struct {
		budget, first int
		want          string
	}{
		{0, 0, ""}, {2, 2, ""}, {15, 0, "אא\nבב\nגג\n"}, {15, 2, "בב\nגג\nדד\n"}, {15, 4, "גג\nדד\nהה\n"},
		{30, 3, "אא\nבב\nגג\nדד\nהה\n"},
	} {
		got := newTranscript(segs, tc.budget).window(tc.first, tc.first+1)
		if got != tc.want || !utf8.ValidString(got) || len(got) > tc.budget {
			t.Errorf("budget %d, first %d: %q, want %q", tc.budget, tc.first, got, tc.want)
		}
	}
}

type recordingClient struct {
	requests [][]openai.ChatCompletionMessage
}

func (c *recordingClient) CreateChatCompletion(ctx context.Context, req openai.ChatCompletionRequest) (openai.ChatCompletionResponse, error) {
	c.requests = append(c.requests, req.Messages)
	reply := `[{"id":1,"text":"First translation"}]`
	if len(c.requests) == 2 {
		reply = `[{"id":2,"text":"Second translation"}]`
	}
	return fakeClient{reply, "stop"}.CreateChatCompletion(ctx, req)
}

func TestOnlyOriginalSpeechCarriesAcrossBatches(t *testing.T) {
	c := &recordingClient{}
	r := NewLlmRefiner(RefineConfig{Chunk: 1, ContextBytes: 240000})
	r.client = c
	_, err := r.Refine(context.Background(), []segment.Segment{{Text: "שלום"}, {Text: "עולם"}})
	if err != nil || len(c.requests) != 2 {
		t.Fatal(err, c.requests)
	}
	for _, messages := range c.requests {
		if len(messages) != 4 || messages[3].Role != openai.ChatMessageRoleUser || !strings.Contains(messages[1].Content, "שלום\nעולם\n") {
			t.Fatalf("missing shared reference or separate target: %+v", messages)
		}
		for _, msg := range messages {
			if strings.Contains(msg.Content, "First translation") {
				t.Fatal("translation leaked into next batch")
			}
		}
	}
	for i := 0; i < 3; i++ {
		if c.requests[0][i].Content != c.requests[1][i].Content {
			t.Errorf("prefix changed at message %d", i)
		}
	}
	if c.requests[0][3].Content == c.requests[1][3].Content {
		t.Error("expected different target cues")
	}
}
