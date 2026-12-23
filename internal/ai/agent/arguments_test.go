package agent

import (
	"testing"

	"panessh/internal/ai/llm"
)

func TestConfigureRedactsExistingHistory(t *testing.T) {
	const secret = "AKIA0000000000000000"
	model := &scriptModel{replies: []llm.Message{{Content: "ok"}, {Content: "ok"}}}
	session := New(Config{Model: model, Gate: &recordGate{allow: true}})
	if err := session.Turn(t.Context(), secret, HostMeta{}, "", nil); err != nil {
		t.Fatal(err)
	}
	session.Configure(&recordGate{allow: true}, true, nil)
	if err := session.Turn(t.Context(), "next "+secret, HostMeta{}, "", nil); err != nil {
		t.Fatal(err)
	}
	for _, message := range model.reqs[1].Messages {
		if message.Content == secret || message.Content == "next "+secret {
			t.Fatal("unredacted history sent")
		}
	}
}
