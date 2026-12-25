package app

import (
	"encoding/json"
	"testing"

	"yingce/backend/internal/model"
)

func TestBoardfixImageResultBounded(t *testing.T) {
	s, db, _ := agentMediaFixture(t)
	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	const key = "layout-fixture"
	task := &model.Task{ID: key, UserID: "user", Status: model.TaskStatusSucceeded, ResultJSON: `{"storageKey":"resource:ref-one"}`}
	c, err := s.repo.CanvasProjectForUser("user", "agent-canvas")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := creationDocument(c.PayloadJSON)
	if err != nil {
		t.Fatal(err)
	}
	item := cloudAgentNodeByID(creationMaps(doc["nodes"]), "cat")
	item["width"] = 400.0
	item["height"] = 225.0
	item["metadata"] = map[string]any{"taskId": key, "status": "loading", "manualSize": true}
	raw, _ := json.Marshal(doc)
	if err := db.Model(c).Update("payload_json", string(raw)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := completeCloudAgentMediaNode(s.repo, "user", "agent-canvas", "cat", task, policy); err != nil {
		t.Fatal(err)
	}
	c, err = s.repo.CanvasProjectForUser("user", "agent-canvas")
	if err != nil {
		t.Fatal(err)
	}
	doc, err = creationDocument(c.PayloadJSON)
	if err != nil {
		t.Fatal(err)
	}
	item = cloudAgentNodeByID(creationMaps(doc["nodes"]), "cat")
	meta := item["metadata"].(map[string]any)
	if item["width"] != 400.0 || item["height"] != 225.0 || meta["naturalWidth"] != 640.0 || meta["naturalHeight"] != 480.0 || meta["manualSize"] != true {
		t.Fatalf("unexpected geometry: %#v", item)
	}
}
