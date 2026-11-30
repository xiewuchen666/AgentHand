package task

import (
	"context"
	"errors"
	"strings"
	"testing"

	"agenthand/internal/taskstate"
)

func TestTaskManageLifecycleAndRestartRecovery(t *testing.T) {
	rt, root := newTaskTestService(t)
	created, err := rt.manageTest(context.Background(), map[string]any{
		"action":                "create",
		"title":                 "Deploy AgentHand",
		"goal":                  "deploy and verify AgentHand",
		"completion_conditions": []string{"health endpoint returns 200"},
		"steps": []map[string]any{
			{"id": "deploy", "title": "Deploy"},
			{"id": "verify", "title": "Verify"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := created["task_id"].(string)
	if _, exists := created["task"]; exists {
		t.Fatalf("create should return compact state: %#v", created)
	}
	for _, checkpoint := range []map[string]any{
		{"action": "checkpoint", "task_id": taskID, "step_id": "deploy", "status": "in_progress", "summary": "deploying"},
		{"action": "checkpoint", "task_id": taskID, "step_id": "deploy", "status": "completed", "summary": "deployed"},
		{"action": "checkpoint", "task_id": taskID, "step_id": "verify", "status": "completed", "summary": "verified"},
	} {
		if _, err := rt.manageTest(context.Background(), checkpoint); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := rt.manageTest(context.Background(), map[string]any{
		"action": "final_review", "task_id": taskID, "status": "pass", "summary": "final verification passed",
		"verified": []string{"health endpoint returned 200"}, "risks": []string{},
	}); err != nil {
		t.Fatal(err)
	}
	completed, err := rt.manageTest(context.Background(), map[string]any{"action": "complete", "task_id": taskID})
	if err != nil {
		t.Fatal(err)
	}
	summary := completed["task_summary"].(map[string]any)
	if summary["status"] != taskstate.StatusCompleted || summary["completed_step_count"] != 2 {
		t.Fatalf("unexpected completion summary: %#v", summary)
	}

	restarted, _ := newTaskTestServiceAt(t, root)
	loaded, err := restarted.manageTest(context.Background(), map[string]any{"action": "get", "task_id": taskID})
	if err != nil {
		t.Fatal(err)
	}
	if loaded["task"].(taskstate.Task).Status != taskstate.StatusCompleted {
		t.Fatalf("task did not survive restart: %#v", loaded)
	}
}

func TestTaskManageCheckpointExposesLiveProgress(t *testing.T) {
	rt, _ := newTaskTestService(t)
	created, err := rt.manageTest(context.Background(), map[string]any{
		"action": "create", "title": "Implement change", "goal": "implement and test",
		"completion_conditions": []string{"tests pass"},
		"steps":                 []map[string]any{{"id": "code", "title": "Write code"}, {"id": "test", "title": "Run tests"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := created["task_id"].(string)
	progress, err := rt.manageTest(context.Background(), map[string]any{
		"action": "checkpoint", "task_id": taskID, "step_id": "code", "status": "in_progress", "summary": "editing task state",
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := progress["task_summary"].(map[string]any)
	current := summary["current_step"].(map[string]any)
	if current["id"] != "code" || current["status"] != taskstate.StepInProgress || summary["summary"] != "editing task state" {
		t.Fatalf("live progress missing: %#v", summary)
	}
	listed, err := rt.manageTest(context.Background(), map[string]any{"action": "list", "status": "active"})
	if err != nil {
		t.Fatal(err)
	}
	items := listed["tasks"].([]map[string]any)
	if len(items) != 1 || items[0]["current_step"].(map[string]any)["id"] != "code" {
		t.Fatalf("task list missing live progress: %#v", listed)
	}
}

func TestTaskManageBatchCheckpointAndModeValidation(t *testing.T) {
	rt, _ := newTaskTestService(t)
	created, err := rt.manageTest(context.Background(), map[string]any{
		"action": "create", "title": "Batch progress", "goal": "record progress atomically",
		"completion_conditions": []string{"done"},
		"steps": []map[string]any{
			{"id": "inspect", "title": "Inspect"},
			{"id": "test", "title": "Test"},
			{"id": "docs", "title": "Docs"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := created["task_id"].(string)
	progress, err := rt.manageTest(context.Background(), map[string]any{
		"action":             "checkpoint",
		"task_id":            taskID,
		"completed_step_ids": []string{"inspect", "test"},
		"current_step_id":    "docs",
		"summary":            "tests passed; writing docs",
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := progress["task_summary"].(map[string]any)
	if summary["completed_step_count"] != 2 || summary["current_step"].(map[string]any)["id"] != "docs" {
		t.Fatalf("unexpected batch checkpoint summary: %#v", summary)
	}

	_, err = rt.manageTest(context.Background(), map[string]any{
		"action":             "checkpoint",
		"task_id":            taskID,
		"step_id":            "docs",
		"status":             "completed",
		"completed_step_ids": []string{"docs"},
		"summary":            "invalid mixed mode",
	})
	var toolErr *ToolError
	if !errors.As(err, &toolErr) || toolErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected mixed checkpoint validation error, got %T: %v", err, err)
	}

	_, err = rt.manageTest(context.Background(), map[string]any{
		"action":             "checkpoint",
		"task_id":            taskID,
		"completed_step_ids": []string{},
		"summary":            "empty batch",
	})
	if err == nil || !strings.Contains(err.Error(), "completed_step_ids or current_step_id") {
		t.Fatalf("empty batch should use batch validation: %v", err)
	}
}

func TestTaskManageFinalReviewDoesNotAutoCompleteSteps(t *testing.T) {
	rt, _ := newTaskTestService(t)
	created, err := rt.manageTest(context.Background(), map[string]any{
		"action": "create", "title": "Review", "goal": "verify progress",
		"completion_conditions": []string{"done"}, "steps": []map[string]any{{"id": "work", "title": "Do work"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = rt.manageTest(context.Background(), map[string]any{
		"action": "final_review", "task_id": created["task_id"], "status": "pass", "summary": "claimed done", "verified": []string{"claim"},
	})
	if err == nil || !strings.Contains(err.Error(), "all task steps completed") {
		t.Fatalf("final_review should reject incomplete steps: %v", err)
	}
}

func TestTaskManageBlockResumeAndLegacyActionRemoval(t *testing.T) {
	rt, _ := newTaskTestService(t)
	created, err := rt.manageTest(context.Background(), map[string]any{
		"action": "create", "title": "Blocked task", "goal": "resume safely", "completion_conditions": []string{"done"},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := created["task_id"].(string)
	blocked, err := rt.manageTest(context.Background(), map[string]any{"action": "block", "task_id": taskID, "summary": "SSH timed out three times"})
	if err != nil {
		t.Fatal(err)
	}
	if blocked["task_summary"].(map[string]any)["status"] != taskstate.StatusBlocked {
		t.Fatalf("unexpected block state: %#v", blocked)
	}
	if _, err := rt.manageTest(context.Background(), map[string]any{"action": "resume", "task_id": taskID, "summary": "network restored"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.manageTest(context.Background(), map[string]any{"action": "complete_after_review", "task_id": taskID}); err == nil {
		t.Fatal("legacy complete_after_review action is still accepted")
	}
}
