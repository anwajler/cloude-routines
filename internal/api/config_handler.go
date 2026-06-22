package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/radutopala/loop/internal/config"
	"github.com/tailscale/hujson"
)

type configResponse struct {
	Path    string         `json:"path"`
	Content map[string]any `json:"content"`
	Raw     string         `json:"raw"`
}

type configSaveRequest struct {
	Content string `json:"content"`
}

const redactedConfigSecret = "********"

var topLevelConfigSecretKeys = map[string]struct{}{
	"discord_token":           {},
	"slack_bot_token":         {},
	"slack_app_token":         {},
	"claude_code_oauth_token": {},
	"anthropic_api_key":       {},
	"codex_api_key":           {},
	"codex_access_token":      {},
}

// handleConfigSchema returns the JSON schema describing all configuration fields.
func (s *Server) handleConfigSchema(w http.ResponseWriter, _ *http.Request) {
	writeHTTPJSON(w, http.StatusOK, config.GlobalConfigSchema(), s.logger)
}

// handleGetConfig reads the global ~/.loop/config.json and returns it as
// structured content plus raw text.
func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	home, err := s.sys.UserHomeDir()
	if err != nil {
		http.Error(w, "cannot determine home directory", http.StatusInternalServerError)
		return
	}
	path := filepath.Join(home, ".loop", "config.json")
	resp := readConfigFile(s.sys, path)
	writeHTTPJSON(w, http.StatusOK, resp, s.logger)
}

// handleSaveConfig writes JSON content to the global ~/.loop/config.json.
func (s *Server) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	var req configSaveRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if _, err := hujson.Standardize([]byte(req.Content)); err != nil {
		http.Error(w, "content is not valid HJSON", http.StatusBadRequest)
		return
	}

	home, err := s.sys.UserHomeDir()
	if err != nil {
		http.Error(w, "cannot determine home directory", http.StatusInternalServerError)
		return
	}
	path := filepath.Join(home, ".loop", "config.json")
	content, err := prepareConfigSaveContent(s.sys, path, []byte(req.Content))
	if err != nil {
		http.Error(w, "content is not valid HJSON", http.StatusBadRequest)
		return
	}
	if err := s.sys.WriteFile(path, content, 0644); err != nil {
		http.Error(w, "failed to write config file", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetProjectConfig reads the project-level .loop/config.json for the
// given channel.
func (s *Server) handleGetProjectConfig(w http.ResponseWriter, r *http.Request) {
	channelID := r.URL.Query().Get("channel_id")
	dirPath, err := s.resolveProjectConfigDirPath(r.Context(), channelID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	path := filepath.Join(dirPath, ".loop", "config.json")
	resp := readConfigFile(s.sys, path)
	writeHTTPJSON(w, http.StatusOK, resp, s.logger)
}

// handleSaveProjectConfig writes JSON content to the project-level
// .loop/config.json for the given channel.
func (s *Server) handleSaveProjectConfig(w http.ResponseWriter, r *http.Request) {
	channelID := r.URL.Query().Get("channel_id")
	dirPath, err := s.resolveProjectConfigDirPath(r.Context(), channelID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var req configSaveRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if _, err := hujson.Standardize([]byte(req.Content)); err != nil {
		http.Error(w, "content is not valid HJSON", http.StatusBadRequest)
		return
	}

	loopDir := filepath.Join(dirPath, ".loop")
	if err := s.sys.MkdirAll(loopDir, 0755); err != nil {
		http.Error(w, "failed to create .loop directory", http.StatusInternalServerError)
		return
	}
	path := filepath.Join(loopDir, "config.json")
	content, err := prepareConfigSaveContent(s.sys, path, []byte(req.Content))
	if err != nil {
		http.Error(w, "content is not valid HJSON", http.StatusBadRequest)
		return
	}
	if err := s.sys.WriteFile(path, content, 0644); err != nil {
		http.Error(w, "failed to write config file", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// resolveProjectConfigDirPath returns the directory to use for project config.
// For worktree channels it returns the parent channel's dir path, so all
// worktrees share the root project's .loop/config.json.
func (s *Server) resolveProjectConfigDirPath(ctx context.Context, channelID string) (string, error) {
	if channelID == "" {
		return "", fmt.Errorf("dir_path or channel_id is required")
	}
	if s.store == nil {
		return "", fmt.Errorf("channel lookup not configured")
	}
	ch, err := s.store.GetChannel(ctx, channelID)
	if err != nil {
		return "", fmt.Errorf("looking up channel: %w", err)
	}
	if ch == nil {
		return "", fmt.Errorf("channel %s not found", channelID)
	}
	// Worktree channels delegate config to the parent project.
	if ch.Worktree && ch.ParentID != "" {
		parent, err := s.store.GetChannel(ctx, ch.ParentID)
		if err != nil {
			return "", fmt.Errorf("looking up parent channel: %w", err)
		}
		if parent != nil && parent.DirPath != "" {
			return parent.DirPath, nil
		}
	}
	if ch.DirPath == "" {
		if s.loopDir != "" {
			return filepath.Join(s.loopDir, channelID, "work"), nil
		}
		return "", fmt.Errorf("channel %s has no dir_path", channelID)
	}
	return ch.DirPath, nil
}

// resolveWorkflowConfigPaths returns dirPath and parentDirPath for workflow
// config resolution. For worktree channels, parentDirPath is set to the parent
// channel's dir so that three-layer merging (global → parent → worktree) can
// be performed. For regular channels/threads, parentDirPath is empty.
func (s *Server) resolveWorkflowConfigPaths(ctx context.Context, channelID string) (dirPath, parentDirPath string, err error) {
	if channelID == "" {
		return "", "", fmt.Errorf("channel_id is required")
	}
	if s.store == nil {
		return "", "", fmt.Errorf("channel lookup not configured")
	}
	ch, err := s.store.GetChannel(ctx, channelID)
	if err != nil {
		return "", "", fmt.Errorf("looking up channel: %w", err)
	}
	if ch == nil {
		return "", "", fmt.Errorf("channel %s not found", channelID)
	}
	if ch.Worktree && ch.ParentID != "" {
		parent, err := s.store.GetChannel(ctx, ch.ParentID)
		if err != nil {
			return ch.DirPath, "", nil
		}
		if parent != nil && parent.DirPath != "" {
			return ch.DirPath, parent.DirPath, nil
		}
	}
	if ch.DirPath == "" {
		if s.loopDir != "" {
			return filepath.Join(s.loopDir, channelID, "work"), "", nil
		}
		return "", "", fmt.Errorf("channel %s has no dir_path", channelID)
	}
	return ch.DirPath, "", nil
}

// readConfigFile reads a config file and returns a configResponse.
// If the file does not exist, it returns a response with nil content and empty raw.
func readConfigFile(sys serverSystem, path string) configResponse {
	data, err := sys.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return configResponse{Path: path}
		}
		return configResponse{Path: path}
	}

	raw := string(data)

	// Standardize HJSON to valid JSON for parsing.
	standardized, err := hujson.Standardize(data)
	if err != nil {
		// Return raw even if HJSON parsing fails.
		return configResponse{Path: path, Raw: raw}
	}

	var content map[string]any
	if err := json.Unmarshal(standardized, &content); err != nil {
		return configResponse{Path: path, Raw: raw}
	}

	redacted, changed := redactConfigContent(content, nil)
	if changed {
		if data, err := json.MarshalIndent(redacted, "", "  "); err == nil {
			raw = string(data)
		}
	}

	return configResponse{Path: path, Content: redacted, Raw: raw}
}

func prepareConfigSaveContent(sys serverSystem, path string, incoming []byte) ([]byte, error) {
	validate := append([]byte(nil), incoming...)
	if _, err := hujson.Standardize(validate); err != nil {
		return nil, err
	}
	if !strings.Contains(string(incoming), redactedConfigSecret) {
		return incoming, nil
	}
	existing, err := sys.ReadFile(path)
	if err != nil {
		return incoming, nil
	}
	if restored, changed := restoreRedactedConfigSecrets(existing, incoming); changed {
		return restored, nil
	}
	return incoming, nil
}

func decodeConfigContent(data []byte) (map[string]any, error) {
	standardized, err := hujson.Standardize(data)
	if err != nil {
		return nil, err
	}
	var content map[string]any
	if err := json.Unmarshal(standardized, &content); err != nil {
		return nil, err
	}
	return content, nil
}

func restoreRedactedConfigSecrets(existingData, incomingData []byte) ([]byte, bool) {
	existing, err := decodeConfigContent(existingData)
	if err != nil {
		return incomingData, false
	}
	incoming, err := decodeConfigContent(incomingData)
	if err != nil {
		return incomingData, false
	}
	if !restoreRedactedSecrets(existing, incoming, nil) {
		return incomingData, false
	}
	data, err := json.MarshalIndent(incoming, "", "  ")
	if err != nil {
		return incomingData, false
	}
	return data, true
}

func restoreRedactedSecrets(existing, incoming map[string]any, path []string) bool {
	changed := false
	for key, value := range incoming {
		if valueString, ok := value.(string); ok && isConfigSecretPath(path, key) && valueString == redactedConfigSecret {
			if existingValue, ok := existing[key]; ok {
				incoming[key] = existingValue
				changed = true
			}
			continue
		}
		incomingMap, incomingOK := value.(map[string]any)
		existingMap, existingOK := existing[key].(map[string]any)
		if incomingOK && existingOK {
			if restoreRedactedSecrets(existingMap, incomingMap, append(path, key)) {
				changed = true
			}
		}
	}
	return changed
}

func redactConfigContent(content map[string]any, path []string) (map[string]any, bool) {
	out := make(map[string]any, len(content))
	changed := false
	for key, value := range content {
		if isConfigSecretPath(path, key) && hasConfigSecretValue(value) {
			out[key] = redactedConfigSecret
			changed = true
			continue
		}
		switch typed := value.(type) {
		case map[string]any:
			nested, nestedChanged := redactConfigContent(typed, append(path, key))
			out[key] = nested
			changed = changed || nestedChanged
		default:
			out[key] = value
		}
	}
	return out, changed
}

func hasConfigSecretValue(value any) bool {
	if s, ok := value.(string); ok {
		return s != "" && s != redactedConfigSecret
	}
	return value != nil
}

func isConfigSecretPath(path []string, key string) bool {
	if len(path) == 0 {
		_, ok := topLevelConfigSecretKeys[key]
		return ok
	}
	if len(path) == 1 && path[0] == "envs" {
		return isSecretLikeConfigKey(key)
	}
	if len(path) == 3 && path[0] == "harnesses" && path[2] == "env" {
		return isSecretLikeConfigKey(key)
	}
	return false
}

func isSecretLikeConfigKey(key string) bool {
	normalized := strings.ToLower(key)
	return strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "password") ||
		strings.Contains(normalized, "api_key") ||
		strings.Contains(normalized, "access_key") ||
		strings.Contains(normalized, "private_key")
}
