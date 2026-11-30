package task

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"agenthand/internal/config"
	"agenthand/internal/taskstate"
)

func newTaskTestService(t *testing.T) (*Service, string) {
	t.Helper()
	return newTaskTestServiceAt(t, t.TempDir())
}

func newTaskTestServiceAt(t *testing.T, root string) (*Service, string) {
	t.Helper()
	cfg := &config.Config{AgentHandDefaultDir: root, AgentHandHome: filepath.Join(root, ".agenthand")}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	tasks, err := taskstate.New(filepath.Join(cfg.AgentHandHome, "tasks"))
	if err != nil {
		t.Fatal(err)
	}
	return New(func() config.Config { return *cfg }, tasks), root
}

func (s *Service) manageTest(ctx context.Context, args map[string]any) (Result, error) {
	data, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	var req ManageRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, err
	}
	return s.Manage(ctx, req)
}
