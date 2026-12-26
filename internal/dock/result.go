package dock

import (
	"encoding/json"
	"os"
	"strconv"
)

// SwitcherResult represents the atomic selection record persisted by `ide switch`.
type SwitcherResult struct {
	Action  string `json:"action"`
	Target  string `json:"target"`
	Pressed string `json:"pressed"`
	Agent   string `json:"agent,omitempty"`
	Layout  string `json:"layout,omitempty"`
}

// WriteSwitcherResult atomically persists res to resPath (mode 0600).
func WriteSwitcherResult(resPath string, res SwitcherResult) error {
	if resPath == "" {
		return nil
	}
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := resPath + ".tmp." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, resPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReadSwitcherResult reads a SwitcherResult JSON file if present and valid.
func ReadSwitcherResult(resPath string) (*SwitcherResult, bool) {
	if resPath == "" {
		return nil, false
	}
	raw, err := os.ReadFile(resPath)
	if err != nil {
		return nil, false
	}
	var res SwitcherResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, false
	}
	return &res, true
}
