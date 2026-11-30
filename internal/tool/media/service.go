package media

import (
	"agenthand/internal/config"
	"agenthand/internal/workspace"
)

type CommandEnv func(extra map[string]string) ([]string, error)

type Service struct {
	cfg        config.Config
	ws         *workspace.Workspace
	commandEnv CommandEnv
}

func New(cfg config.Config, ws *workspace.Workspace, commandEnv CommandEnv) *Service {
	return &Service{cfg: cfg, ws: ws, commandEnv: commandEnv}
}
