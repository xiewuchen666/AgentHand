package media

import (
	"os"
	"path/filepath"
	"strings"
)

type ControlPath struct {
	Abs     string
	Display string
}

func (s *Service) agentHandRoot() (ControlPath, error) {
	if s.cfg.AgentHandHome == "" {
		return ControlPath{}, toolError("AGENT_DOCK_DISABLED", "AgentHand home is not configured", "validation")
	}
	abs := filepath.Clean(s.cfg.AgentHandHome)
	return ControlPath{Abs: abs, Display: abs}, nil
}

func (s *Service) resolveControlForWrite(path string) (ControlPath, error) {
	return s.resolveAgentHandPath(path, false)
}

func (s *Service) resolveControlExisting(path string) (ControlPath, error) {
	p, err := s.resolveAgentHandPath(path, true)
	if err != nil {
		return ControlPath{}, err
	}
	if _, err := os.Stat(p.Abs); err != nil {
		return ControlPath{}, err
	}
	return p, nil
}

func (s *Service) resolveAgentHandPath(path string, existing bool) (ControlPath, error) {
	root, err := s.agentHandRoot()
	if err != nil {
		return ControlPath{}, err
	}
	var abs string
	if filepath.IsAbs(path) {
		abs = filepath.Clean(path)
	} else {
		abs = filepath.Clean(filepath.Join(root.Abs, path))
	}
	if !isWithinRoot(root.Abs, abs) {
		return ControlPath{}, toolError("PATH_OUTSIDE_AGENT_DOCK", "path escapes AgentHand directory", "validation")
	}
	if existing {
		if _, err := os.Stat(abs); err != nil {
			return ControlPath{}, err
		}
	}
	return ControlPath{Abs: abs, Display: displayControlPath(root, abs)}, nil
}

func displayControlPath(root ControlPath, abs string) string {
	if root.Display == root.Abs {
		return abs
	}
	rel, err := filepath.Rel(root.Abs, abs)
	if err != nil || rel == "." {
		return root.Display
	}
	return filepath.ToSlash(filepath.Join(root.Display, rel))
}

func isWithinRoot(root, candidate string) bool {
	root = filepath.Clean(root)
	candidate = filepath.Clean(candidate)
	if candidate == root {
		return true
	}
	return strings.HasPrefix(candidate, root+string(os.PathSeparator))
}
