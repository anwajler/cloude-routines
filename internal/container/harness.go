package container

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/radutopala/loop/internal/agent"
	"github.com/radutopala/loop/internal/config"
)

type agentHarness interface {
	Name() string
	BuildCommand(cfg *config.Config, profile config.HarnessConfig, mcpConfigPath string, req *agent.AgentRequest) []string
	ParseOutput(r io.Reader, cb streamCallbacks, profile config.HarnessConfig) (*agent.AgentResponse, error)
}

type resolvedHarness struct {
	ProfileName string
	Profile     config.HarnessConfig
	Adapter     agentHarness
}

func resolveHarness(cfg *config.Config, req *agent.AgentRequest) (*resolvedHarness, error) {
	name := req.HarnessProfile
	if name == "" {
		name = req.Harness
	}
	if name == "" {
		name = cfg.DefaultHarness
	}
	if name == "" {
		name = "claude"
	}

	profile, ok := cfg.Harnesses[name]
	if !ok {
		profile = config.HarnessConfig{Type: name}
	}
	if req.Harness != "" && req.HarnessProfile != "" {
		profile.Type = req.Harness
	}
	if profile.Type == "" {
		profile.Type = name
	}
	if req.Model != "" {
		profile.Model = req.Model
	}

	adapter, err := harnessAdapter(profile.Type)
	if err != nil {
		return nil, err
	}
	return &resolvedHarness{ProfileName: name, Profile: profile, Adapter: adapter}, nil
}

func harnessAdapter(harnessType string) (agentHarness, error) {
	switch strings.ToLower(harnessType) {
	case "", "claude":
		return claudeHarness{}, nil
	case "codex":
		return codexHarness{}, nil
	case "opencode":
		return opencodeHarness{}, nil
	case "pi":
		return piHarness{}, nil
	case "exec":
		return execHarness{}, nil
	default:
		return nil, fmt.Errorf("unsupported harness %q", harnessType)
	}
}

type claudeHarness struct{}

func (claudeHarness) Name() string { return "claude" }

func (claudeHarness) BuildCommand(cfg *config.Config, profile config.HarnessConfig, mcpConfigPath string, req *agent.AgentRequest) []string {
	merged := *cfg
	if profile.Bin != "" {
		merged.ClaudeBinPath = profile.Bin
	}
	if profile.Model != "" {
		merged.ClaudeModel = profile.Model
	}
	return buildClaudeCmd(&merged, mcpConfigPath, req)
}

func (claudeHarness) ParseOutput(r io.Reader, cb streamCallbacks, _ config.HarnessConfig) (*agent.AgentResponse, error) {
	claudeResp, err := scanStreamJSON(r, cb)
	if err != nil {
		return nil, err
	}
	if claudeResp.IsError {
		return &agent.AgentResponse{
			SessionID: claudeResp.SessionID,
			Error:     claudeResp.Result,
		}, fmt.Errorf("claude returned error: %s", claudeResp.Result)
	}
	return &agent.AgentResponse{
		Response:   claudeResp.Result,
		SessionID:  claudeResp.SessionID,
		DurationMs: claudeResp.DurationMs,
		NumTurns:   claudeResp.NumTurns,
		StopReason: claudeResp.StopReason,
		Model:      claudeResp.Model,
	}, nil
}

type codexHarness struct{}

func (codexHarness) Name() string { return "codex" }

func (codexHarness) BuildCommand(_ *config.Config, profile config.HarnessConfig, mcpConfigPath string, req *agent.AgentRequest) []string {
	bin := stringDefault(profile.Bin, "codex")
	prompt := promptWithSystem(req)
	cmd := []string{bin, "exec", "--json"}
	if profile.Model != "" {
		cmd = append(cmd, "--model", profile.Model)
	}
	args, hasPrompt := expandHarnessArgs(profile.Args, prompt, mcpConfigPath, profile.Model)
	cmd = append(cmd, args...)
	if !hasPrompt {
		cmd = append(cmd, prompt)
	}
	return cmd
}

func (codexHarness) ParseOutput(r io.Reader, cb streamCallbacks, profile config.HarnessConfig) (*agent.AgentResponse, error) {
	return parseCodexJSONOutput(r, cb, profile.Model)
}

type opencodeHarness struct{}

func (opencodeHarness) Name() string { return "opencode" }

func (opencodeHarness) BuildCommand(_ *config.Config, profile config.HarnessConfig, mcpConfigPath string, req *agent.AgentRequest) []string {
	bin := stringDefault(profile.Bin, "opencode")
	prompt := promptWithSystem(req)
	cmd := []string{bin, "run"}
	if profile.Model != "" {
		cmd = append(cmd, "--model", profile.Model)
	}
	args, hasPrompt := expandHarnessArgs(profile.Args, prompt, mcpConfigPath, profile.Model)
	cmd = append(cmd, args...)
	if !hasPrompt {
		cmd = append(cmd, prompt)
	}
	return cmd
}

func (opencodeHarness) ParseOutput(r io.Reader, cb streamCallbacks, profile config.HarnessConfig) (*agent.AgentResponse, error) {
	return parsePlainHarnessOutput(r, cb, profile.Model)
}

type piHarness struct{}

func (piHarness) Name() string { return "pi" }

func (piHarness) BuildCommand(_ *config.Config, profile config.HarnessConfig, mcpConfigPath string, req *agent.AgentRequest) []string {
	bin := stringDefault(profile.Bin, "pi")
	prompt := promptWithSystem(req)
	cmd := []string{bin, "run"}
	if profile.Model != "" {
		cmd = append(cmd, "--model", profile.Model)
	}
	args, hasPrompt := expandHarnessArgs(profile.Args, prompt, mcpConfigPath, profile.Model)
	cmd = append(cmd, args...)
	if !hasPrompt {
		cmd = append(cmd, prompt)
	}
	return cmd
}

func (piHarness) ParseOutput(r io.Reader, cb streamCallbacks, profile config.HarnessConfig) (*agent.AgentResponse, error) {
	return parsePlainHarnessOutput(r, cb, profile.Model)
}

type execHarness struct{}

func (execHarness) Name() string { return "exec" }

func (execHarness) BuildCommand(_ *config.Config, profile config.HarnessConfig, mcpConfigPath string, req *agent.AgentRequest) []string {
	bin := profile.Bin
	if bin == "" {
		bin = "/bin/sh"
	}
	prompt := promptWithSystem(req)
	args, _ := expandHarnessArgs(profile.Args, prompt, mcpConfigPath, profile.Model)
	if len(args) == 0 && bin == "/bin/sh" {
		args = []string{"-c", prompt}
	} else if len(args) == 0 {
		args = []string{prompt}
	}
	return append([]string{bin}, args...)
}

func (execHarness) ParseOutput(r io.Reader, cb streamCallbacks, profile config.HarnessConfig) (*agent.AgentResponse, error) {
	return parsePlainHarnessOutput(r, cb, profile.Model)
}

func parsePlainHarnessOutput(r io.Reader, cb streamCallbacks, model string) (*agent.AgentResponse, error) {
	var lines []string
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(strings.Join(lines, "\n"))
	if text != "" && cb.onTurn != nil {
		cb.onTurn(text)
	}
	return &agent.AgentResponse{
		Response: text,
		Model:    model,
	}, nil
}

func parseCodexJSONOutput(r io.Reader, cb streamCallbacks, model string) (*agent.AgentResponse, error) {
	type codexItem struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	type codexEvent struct {
		Type    string     `json:"type"`
		Item    *codexItem `json:"item"`
		Message string     `json:"message"`
	}

	var rawLines []string
	var messages []string
	var errText string
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		rawLines = append(rawLines, line)
		var ev codexEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.Type == "item.completed" && ev.Item != nil && ev.Item.Type == "agent_message" && ev.Item.Text != "" {
			messages = append(messages, ev.Item.Text)
			if cb.onTurn != nil {
				cb.onTurn(ev.Item.Text)
			}
		}
		if ev.Type == "error" && ev.Message != "" {
			errText = ev.Message
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	response := strings.TrimSpace(strings.Join(messages, "\n"))
	if response == "" {
		response = strings.TrimSpace(strings.Join(rawLines, "\n"))
		if response != "" && cb.onTurn != nil {
			cb.onTurn(response)
		}
	}
	resp := &agent.AgentResponse{Response: response, Model: model}
	if errText != "" {
		resp.Error = errText
		return resp, fmt.Errorf("codex returned error: %s", errText)
	}
	return resp, nil
}

func promptWithSystem(req *agent.AgentRequest) string {
	prompt := req.BuildPrompt()
	if strings.TrimSpace(req.SystemPrompt) == "" {
		return prompt
	}
	return strings.TrimSpace(req.SystemPrompt) + "\n\n" + prompt
}

func expandHarnessArgs(args []string, prompt, mcpConfigPath, model string) ([]string, bool) {
	out := make([]string, 0, len(args))
	hasPrompt := false
	for _, arg := range args {
		if strings.Contains(arg, "{{prompt}}") {
			hasPrompt = true
		}
		arg = strings.ReplaceAll(arg, "{{prompt}}", prompt)
		arg = strings.ReplaceAll(arg, "{{mcp_config}}", mcpConfigPath)
		arg = strings.ReplaceAll(arg, "{{model}}", model)
		out = append(out, arg)
	}
	return out, hasPrompt
}

func stringDefault(v, def string) string {
	if v != "" {
		return v
	}
	return def
}
