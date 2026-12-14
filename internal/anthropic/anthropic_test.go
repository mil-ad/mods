package anthropic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mil-ad/mods/internal/proto"
)

// captureRequest runs one streaming request against a fake server and
// returns the JSON body and headers the SDK sent.
func captureRequest(t *testing.T, cfg Config) (map[string]any, http.Header) {
	t.Helper()
	var body []byte
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		header = r.Header.Clone()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	t.Cleanup(srv.Close)

	cfg.AuthToken = "test-key"
	cfg.BaseURL = srv.URL + "/v1"
	cfg.HTTPClient = srv.Client()
	s := New(cfg).Request(context.Background(), proto.Request{
		Model: "claude-sonnet-5-5",
		Messages: []proto.Message{
			{Role: proto.RoleSystem, Content: "be brief"},
			{Role: proto.RoleUser, Content: "hi"},
		},
	})
	for s.Next() {
	}
	if err := s.Err(); err != nil {
		t.Fatalf("stream error: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode body %q: %v", body, err)
	}
	return got, header
}

func TestRequestDefaults(t *testing.T) {
	got, header := captureRequest(t, Config{})

	if oc, _ := got["output_config"].(map[string]any); oc["effort"] != "low" {
		t.Errorf("output_config = %v, want effort low", got["output_config"])
	}
	if cc, _ := got["cache_control"].(map[string]any); cc["type"] != "ephemeral" {
		t.Errorf("cache_control = %v, want ephemeral", got["cache_control"])
	}
	if got["max_tokens"] != float64(64000) {
		t.Errorf("max_tokens = %v, want 64000", got["max_tokens"])
	}
	for _, k := range []string{"temperature", "top_p", "top_k", "thinking"} {
		if _, ok := got[k]; ok {
			t.Errorf("unexpected %q in request", k)
		}
	}
	if v := header.Get("Anthropic-Version"); v != "2026-10-21" {
		t.Errorf("anthropic-version = %q, want 2026-10-21", v)
	}
	if v := header.Get("Authorization"); v != "Bearer test-key" {
		t.Errorf("authorization = %q", v)
	}
}

func TestRequestEffort(t *testing.T) {
	got, _ := captureRequest(t, Config{Effort: "high"})
	if oc, _ := got["output_config"].(map[string]any); oc["effort"] != "high" {
		t.Errorf("output_config = %v, want effort high", got["output_config"])
	}

	got, _ = captureRequest(t, Config{Effort: EffortNone})
	if _, ok := got["output_config"]; ok {
		t.Errorf("output_config = %v, want omitted", got["output_config"])
	}
}

func TestToProtoMessageRoundTrip(t *testing.T) {
	_, msgs := fromProtoMessages([]proto.Message{
		{Role: proto.RoleUser, Content: "question"},
		{Role: proto.RoleAssistant, Content: "answer"},
	})
	for i, want := range []proto.Message{
		{Role: proto.RoleUser, Content: "question"},
		{Role: proto.RoleAssistant, Content: "answer"},
	} {
		got := toProtoMessage(msgs[i])
		if got.Role != want.Role || got.Content != want.Content {
			t.Errorf("message %d = %+v, want %+v", i, got, want)
		}
	}
}
