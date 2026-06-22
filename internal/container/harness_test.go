package container

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/radutopala/loop/internal/agent"
	"github.com/radutopala/loop/internal/config"
)

func TestResolveHarnessDefaultsToClaude(t *testing.T) {
	cfg := &config.Config{
		DefaultHarness: "claude",
		Harnesses: map[string]config.HarnessConfig{
			"claude": {Type: "claude", Bin: "claude", Model: "sonnet"},
		},
	}

	h, err := resolveHarness(cfg, &agent.AgentRequest{})
	require.NoError(t, err)
	require.Equal(t, "claude", h.Adapter.Name())
	require.Equal(t, "claude", h.ProfileName)
	require.Equal(t, "sonnet", h.Profile.Model)
}

func TestResolveHarnessRequestModelOverridesProfile(t *testing.T) {
	cfg := &config.Config{
		Harnesses: map[string]config.HarnessConfig{
			"codex": {Type: "codex", Bin: "codex", Model: "gpt-5-codex"},
		},
	}

	h, err := resolveHarness(cfg, &agent.AgentRequest{
		Harness: "codex",
		Model:   "gpt-5",
	})
	require.NoError(t, err)
	require.Equal(t, "codex", h.Adapter.Name())
	require.Equal(t, "gpt-5", h.Profile.Model)
}

func TestCodexHarnessBuildCommand(t *testing.T) {
	req := &agent.AgentRequest{
		SystemPrompt: "system rules",
		Prompt:       "do the task",
	}
	profile := config.HarnessConfig{
		Bin:   "codex",
		Model: "gpt-5-codex",
		Args:  []string{"--config", "{{mcp_config}}"},
	}

	cmd := codexHarness{}.BuildCommand(&config.Config{}, profile, "/tmp/mcp.json", req)
	require.Equal(t, []string{
		"codex",
		"exec",
		"--json",
		"--model",
		"gpt-5-codex",
		"--config",
		"/tmp/mcp.json",
		"system rules\n\ndo the task",
	}, cmd)
}

func TestExecHarnessBuildCommandExpandsPrompt(t *testing.T) {
	req := &agent.AgentRequest{Prompt: "hello"}
	profile := config.HarnessConfig{
		Bin:  "/usr/local/bin/custom",
		Args: []string{"--mcp", "{{mcp_config}}", "--prompt", "{{prompt}}"},
	}

	cmd := execHarness{}.BuildCommand(&config.Config{}, profile, "/tmp/mcp.json", req)
	require.Equal(t, []string{"/usr/local/bin/custom", "--mcp", "/tmp/mcp.json", "--prompt", "hello"}, cmd)
}

func TestParseCodexJSONOutput(t *testing.T) {
	input := `{"type":"item.completed","item":{"type":"agent_message","text":"done"}}` + "\n"

	resp, err := parseCodexJSONOutput(strings.NewReader(input), streamCallbacks{}, "gpt-5-codex")
	require.NoError(t, err)
	require.Equal(t, "done", resp.Response)
	require.Equal(t, "gpt-5-codex", resp.Model)
}
