package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/radutopala/loop/internal/types"
)

type scheduleTaskInput struct {
	Name            string `json:"name,omitempty" jsonschema:"Optional automation name"`
	Description     string `json:"description,omitempty" jsonschema:"Optional automation description"`
	Workdir         string `json:"workdir,omitempty" jsonschema:"Working directory for the automation. If set, the backend can resolve or create a local execution channel for it."`
	Schedule        string `json:"schedule" jsonschema:"Cron expression (e.g. 0 9 * * *), Go time.Duration (e.g. 5m, 1h), or RFC3339 timestamp (e.g. 2026-02-09T14:30:00Z) for once type. Ignored (leave empty) for manual tasks."`
	Type            string `json:"type" jsonschema:"Task type: cron, interval, once, or manual (manual tasks have no schedule and only run when triggered)"`
	Prompt          string `json:"prompt,omitempty" jsonschema:"The prompt to execute on schedule (required unless workflow_name is set)"`
	TemplateName    string `json:"template_name,omitempty" jsonschema:"Optional template name to associate with this task (for identification and deduplication)"`
	AutoDeleteSec   int    `json:"auto_delete_sec,omitempty" jsonschema:"Seconds after execution to auto-delete the thread (0 = disabled)"`
	Worktree        bool   `json:"worktree,omitempty" jsonschema:"If true, run the task in an isolated git worktree instead of the parent channel directory"`
	OriginBranch    string `json:"origin_branch,omitempty" jsonschema:"Git branch to base the worktree on (default: auto-detect from parent HEAD)"`
	UpdateBeforeRun bool   `json:"update_before_run,omitempty" jsonschema:"If true, instruct the agent to update the worktree to latest origin branch before each run"`
	WorkflowName    string `json:"workflow_name,omitempty" jsonschema:"Name of the workflow to run on schedule (mutually exclusive with prompt)"`
	WorkflowInputs  string `json:"workflow_inputs,omitempty" jsonschema:"JSON object of inputs to pass to the workflow (e.g. {\"issue_url\": \"...\"})"`
	Harness         string `json:"harness,omitempty" jsonschema:"Optional harness type/profile to run this task with (default: claude)"`
	HarnessProfile  string `json:"harness_profile,omitempty" jsonschema:"Optional named harness profile from Loop config"`
	Model           string `json:"model,omitempty" jsonschema:"Optional model override for this automation"`
}

type createAutomationInput struct {
	Name            string `json:"name,omitempty" jsonschema:"Optional automation name"`
	Description     string `json:"description,omitempty" jsonschema:"Optional automation description"`
	Workdir         string `json:"workdir,omitempty" jsonschema:"Working directory for the automation. If set, the backend can resolve or create a local execution channel for it."`
	Schedule        string `json:"schedule" jsonschema:"Cron expression (e.g. 0 9 * * *), Go time.Duration (e.g. 5m, 1h), or RFC3339 timestamp (e.g. 2026-02-09T14:30:00Z) for once type. Ignored (leave empty) for manual automations."`
	Type            string `json:"type" jsonschema:"Automation type: cron, interval, once, or manual"`
	Prompt          string `json:"prompt" jsonschema:"The prompt to execute"`
	TemplateName    string `json:"template_name,omitempty" jsonschema:"Optional template name for identification and deduplication"`
	AutoDeleteSec   int    `json:"auto_delete_sec,omitempty" jsonschema:"Seconds after execution to auto-delete the run thread (0 = disabled)"`
	Worktree        bool   `json:"worktree,omitempty" jsonschema:"If true, run in an isolated git worktree"`
	OriginBranch    string `json:"origin_branch,omitempty" jsonschema:"Git branch to base the worktree on (default: auto-detect from parent HEAD)"`
	UpdateBeforeRun bool   `json:"update_before_run,omitempty" jsonschema:"If true, update the worktree before each run"`
	Harness         string `json:"harness,omitempty" jsonschema:"Optional harness type/profile to run this automation with (default: claude)"`
	HarnessProfile  string `json:"harness_profile,omitempty" jsonschema:"Optional named harness profile from config"`
	Model           string `json:"model,omitempty" jsonschema:"Optional model override for this automation"`
}

type cancelTaskInput struct {
	TaskID int64 `json:"task_id" jsonschema:"The ID of the task to cancel"`
}

type toggleTaskInput struct {
	TaskID  int64 `json:"task_id" jsonschema:"The ID of the task to enable or disable"`
	Enabled bool  `json:"enabled" jsonschema:"Whether to enable (true) or disable (false) the task"`
}

type editTaskInput struct {
	TaskID          int64   `json:"task_id" jsonschema:"The ID of the task to edit"`
	Name            *string `json:"name,omitempty" jsonschema:"New automation name"`
	Description     *string `json:"description,omitempty" jsonschema:"New automation description"`
	Workdir         *string `json:"workdir,omitempty" jsonschema:"New working directory"`
	Schedule        *string `json:"schedule,omitempty" jsonschema:"New schedule expression (cron, Go time.Duration, or RFC3339 timestamp for once type)"`
	Type            *string `json:"type,omitempty" jsonschema:"New task type: cron, interval, once, or manual"`
	Prompt          *string `json:"prompt,omitempty" jsonschema:"New prompt to execute on schedule"`
	AutoDeleteSec   *int    `json:"auto_delete_sec,omitempty" jsonschema:"Seconds after execution to auto-delete the thread (0 = disabled)"`
	Worktree        *bool   `json:"worktree,omitempty" jsonschema:"If true, run the task in an isolated git worktree instead of the parent channel directory"`
	OriginBranch    *string `json:"origin_branch,omitempty" jsonschema:"Git branch to base the worktree on"`
	UpdateBeforeRun *bool   `json:"update_before_run,omitempty" jsonschema:"If true, instruct the agent to update the worktree to latest origin branch before each run"`
	WorkflowName    *string `json:"workflow_name,omitempty" jsonschema:"Name of the workflow to run on schedule"`
	WorkflowInputs  *string `json:"workflow_inputs,omitempty" jsonschema:"JSON object of inputs to pass to the workflow"`
	Harness         *string `json:"harness,omitempty" jsonschema:"Optional harness type/profile to run this task with"`
	HarnessProfile  *string `json:"harness_profile,omitempty" jsonschema:"Optional named harness profile from Loop config"`
	Model           *string `json:"model,omitempty" jsonschema:"Optional model override"`
}

type showTaskInput struct {
	TaskID int64 `json:"task_id" jsonschema:"The ID of the task to show"`
}

type listTasksInput struct{}

type automationIDInput struct {
	AutomationID int64 `json:"automation_id" jsonschema:"The ID of the automation"`
}

type updateAutomationInput struct {
	AutomationID    int64   `json:"automation_id" jsonschema:"The ID of the automation to update"`
	Name            *string `json:"name,omitempty" jsonschema:"New automation name"`
	Description     *string `json:"description,omitempty" jsonschema:"New automation description"`
	Workdir         *string `json:"workdir,omitempty" jsonschema:"New working directory"`
	Schedule        *string `json:"schedule,omitempty" jsonschema:"New schedule expression (cron, Go time.Duration, or RFC3339 timestamp for once type)"`
	Type            *string `json:"type,omitempty" jsonschema:"New automation type: cron, interval, once, or manual"`
	Prompt          *string `json:"prompt,omitempty" jsonschema:"New prompt to execute"`
	Enabled         *bool   `json:"enabled,omitempty" jsonschema:"Whether the automation is enabled"`
	AutoDeleteSec   *int    `json:"auto_delete_sec,omitempty" jsonschema:"Seconds after execution to auto-delete the run thread (0 = disabled)"`
	Worktree        *bool   `json:"worktree,omitempty" jsonschema:"If true, run in an isolated git worktree"`
	OriginBranch    *string `json:"origin_branch,omitempty" jsonschema:"Git branch to base the worktree on"`
	UpdateBeforeRun *bool   `json:"update_before_run,omitempty" jsonschema:"If true, update the worktree before each run"`
	Harness         *string `json:"harness,omitempty" jsonschema:"Optional harness type/profile"`
	HarnessProfile  *string `json:"harness_profile,omitempty" jsonschema:"Optional named harness profile from Loop config"`
	Model           *string `json:"model,omitempty" jsonschema:"Optional model override"`
}

type listAutomationRunsInput struct {
	AutomationID int64 `json:"automation_id" jsonschema:"The ID of the automation whose runs should be listed"`
}

type getAutomationRunInput struct {
	AutomationID int64 `json:"automation_id" jsonschema:"The ID of the automation"`
	RunID        int64 `json:"run_id" jsonschema:"The ID of the automation run"`
}

func normalizeScheduleInput(taskType, schedule string) (string, *mcp.CallToolResult) {
	switch taskType {
	case "once":
		if _, err := time.Parse(time.RFC3339, schedule); err != nil {
			return schedule, errorResult(fmt.Sprintf("invalid schedule for type \"once\": must be RFC3339 (e.g. 2026-02-09T14:30:00Z): %v", err))
		}
	case "interval":
		if _, err := time.ParseDuration(schedule); err != nil {
			return schedule, errorResult(fmt.Sprintf("invalid schedule for type %q: must be a valid Go time.Duration (e.g. 5m, 1h, 24h): %v", taskType, err))
		}
	case "manual":
		return "", nil
	}
	return schedule, nil
}

func (s *Server) handleCreateAutomation(_ context.Context, _ *mcp.CallToolRequest, input createAutomationInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "create_automation", "schedule", input.Schedule, "type", input.Type, "name", input.Name)

	schedule, errResult := normalizeScheduleInput(input.Type, input.Schedule)
	if errResult != nil {
		return errResult, nil, nil
	}

	body := map[string]any{
		"name":              input.Name,
		"description":       input.Description,
		"workdir":           input.Workdir,
		"schedule":          schedule,
		"type":              input.Type,
		"prompt":            input.Prompt,
		"auto_delete_sec":   input.AutoDeleteSec,
		"worktree":          input.Worktree,
		"origin_branch":     input.OriginBranch,
		"update_before_run": input.UpdateBeforeRun,
	}
	if s.channelID != "" {
		body["channel_id"] = s.channelID
	}
	if input.Harness != "" {
		body["harness"] = input.Harness
	}
	if input.HarnessProfile != "" {
		body["harness_profile"] = input.HarnessProfile
	}
	if input.Model != "" {
		body["model"] = input.Model
	}
	if input.TemplateName != "" {
		body["template_name"] = input.TemplateName
	}
	data, _ := json.Marshal(body)

	type automationResult struct {
		ID int64 `json:"id"`
	}
	result, callErr, err := doAPICall[automationResult](s, "POST", s.apiURL+"/api/automations", http.StatusCreated, data)
	if callErr != nil || err != nil {
		return callErr, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Automation created successfully (ID: %d).", result.ID)},
		},
	}, nil, nil
}

func (s *Server) handleListAutomations(_ context.Context, _ *mcp.CallToolRequest, _ listTasksInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "list_automations", "channel_id", s.channelID)

	type automationEntry struct {
		ID              int64  `json:"id"`
		Name            string `json:"name"`
		Description     string `json:"description"`
		Workdir         string `json:"workdir"`
		Schedule        string `json:"schedule"`
		Type            string `json:"type"`
		Prompt          string `json:"prompt"`
		Enabled         bool   `json:"enabled"`
		NextRunAt       string `json:"next_run_at"`
		AutoDeleteSec   int    `json:"auto_delete_sec"`
		Worktree        bool   `json:"worktree"`
		OriginBranch    string `json:"origin_branch"`
		UpdateBeforeRun bool   `json:"update_before_run"`
		Running         bool   `json:"running"`
		Harness         string `json:"harness"`
		HarnessProfile  string `json:"harness_profile"`
		Model           string `json:"model"`
	}
	url := s.apiURL + "/api/automations"
	if s.channelID != "" {
		url = fmt.Sprintf("%s?channel_id=%s", url, s.channelID)
	}
	automations, callErr, err := doAPICall[[]automationEntry](s, "GET", url, http.StatusOK, nil)
	if callErr != nil || err != nil {
		return callErr, nil, err
	}

	if len(*automations) == 0 {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: "No automations."},
			},
		}, nil, nil
	}

	var text strings.Builder
	for _, a := range *automations {
		label := a.Name
		if label == "" {
			label = types.TruncateString(a.Prompt, 80)
		}
		fmt.Fprintf(&text, "- ID %d: %s (schedule: %s, type: %s, enabled: %v", a.ID, label, a.Schedule, a.Type, a.Enabled)
		if a.Description != "" {
			fmt.Fprintf(&text, ", description: %s", types.TruncateString(a.Description, 80))
		}
		if a.Workdir != "" {
			fmt.Fprintf(&text, ", workdir: %s", a.Workdir)
		}
		if a.AutoDeleteSec > 0 {
			fmt.Fprintf(&text, ", auto_delete: %ds", a.AutoDeleteSec)
		}
		if a.Harness != "" {
			fmt.Fprintf(&text, ", harness: %s", a.Harness)
		}
		if a.HarnessProfile != "" {
			fmt.Fprintf(&text, ", harness_profile: %s", a.HarnessProfile)
		}
		if a.Model != "" {
			fmt.Fprintf(&text, ", model: %s", a.Model)
		}
		if a.Running {
			text.WriteString(", running: true")
		}
		if a.Worktree {
			text.WriteString(", worktree: true")
			if a.OriginBranch != "" {
				fmt.Fprintf(&text, ", branch: %s", a.OriginBranch)
			}
			if a.UpdateBeforeRun {
				text.WriteString(", update_before_run: true")
			}
		}
		text.WriteString(")\n")
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text.String()},
		},
	}, nil, nil
}

func (s *Server) handleGetAutomation(_ context.Context, _ *mcp.CallToolRequest, input automationIDInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "get_automation", "automation_id", input.AutomationID)

	type automationEntry struct {
		ID              int64  `json:"id"`
		Name            string `json:"name"`
		Description     string `json:"description"`
		Workdir         string `json:"workdir"`
		Schedule        string `json:"schedule"`
		Type            string `json:"type"`
		Prompt          string `json:"prompt"`
		Enabled         bool   `json:"enabled"`
		NextRunAt       string `json:"next_run_at"`
		AutoDeleteSec   int    `json:"auto_delete_sec"`
		Worktree        bool   `json:"worktree"`
		OriginBranch    string `json:"origin_branch"`
		UpdateBeforeRun bool   `json:"update_before_run"`
		Running         bool   `json:"running"`
		Harness         string `json:"harness"`
		HarnessProfile  string `json:"harness_profile"`
		Model           string `json:"model"`
	}
	automation, callErr, err := doAPICall[automationEntry](s, "GET", fmt.Sprintf("%s/api/automations/%d", s.apiURL, input.AutomationID), http.StatusOK, nil)
	if callErr != nil || err != nil {
		return callErr, nil, err
	}

	status := "enabled"
	if !automation.Enabled {
		status = "disabled"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "Automation %d\n", automation.ID)
	if automation.Name != "" {
		fmt.Fprintf(&text, "Name: %s\n", automation.Name)
	}
	if automation.Description != "" {
		fmt.Fprintf(&text, "Description: %s\n", automation.Description)
	}
	fmt.Fprintf(&text, "Type: %s\n", automation.Type)
	fmt.Fprintf(&text, "Schedule: %s\n", automation.Schedule)
	fmt.Fprintf(&text, "Status: %s\n", status)
	fmt.Fprintf(&text, "Next run: %s\n", automation.NextRunAt)
	if automation.Workdir != "" {
		fmt.Fprintf(&text, "Workdir: %s\n", automation.Workdir)
	}
	if automation.Harness != "" {
		fmt.Fprintf(&text, "Harness: %s\n", automation.Harness)
	}
	if automation.HarnessProfile != "" {
		fmt.Fprintf(&text, "Harness profile: %s\n", automation.HarnessProfile)
	}
	if automation.Model != "" {
		fmt.Fprintf(&text, "Model: %s\n", automation.Model)
	}
	if automation.Running {
		fmt.Fprintf(&text, "Running: true\n")
	}
	fmt.Fprintf(&text, "Worktree: %v\n", automation.Worktree)
	if automation.OriginBranch != "" {
		fmt.Fprintf(&text, "Origin branch: %s\n", automation.OriginBranch)
	}
	if automation.UpdateBeforeRun {
		fmt.Fprintf(&text, "Update before run: true\n")
	}
	if automation.Prompt != "" {
		fmt.Fprintf(&text, "\nPrompt:\n%s", automation.Prompt)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text.String()},
		},
	}, nil, nil
}

func (s *Server) handleUpdateAutomation(_ context.Context, _ *mcp.CallToolRequest, input updateAutomationInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "update_automation", "automation_id", input.AutomationID)

	body := map[string]any{}
	if input.Name != nil {
		body["name"] = *input.Name
	}
	if input.Description != nil {
		body["description"] = *input.Description
	}
	if input.Workdir != nil {
		body["workdir"] = *input.Workdir
	}
	if input.Schedule != nil {
		body["schedule"] = *input.Schedule
	}
	if input.Type != nil {
		body["type"] = *input.Type
		if *input.Type == "manual" {
			body["schedule"] = ""
		}
	}
	if input.Prompt != nil {
		body["prompt"] = *input.Prompt
	}
	if input.Enabled != nil {
		body["enabled"] = *input.Enabled
	}
	if input.AutoDeleteSec != nil {
		body["auto_delete_sec"] = *input.AutoDeleteSec
	}
	if input.Worktree != nil {
		body["worktree"] = *input.Worktree
	}
	if input.OriginBranch != nil {
		body["origin_branch"] = *input.OriginBranch
	}
	if input.UpdateBeforeRun != nil {
		body["update_before_run"] = *input.UpdateBeforeRun
	}
	if input.Harness != nil {
		body["harness"] = *input.Harness
	}
	if input.HarnessProfile != nil {
		body["harness_profile"] = *input.HarnessProfile
	}
	if input.Model != nil {
		body["model"] = *input.Model
	}
	if len(body) == 0 {
		return errorResult("at least one field is required"), nil, nil
	}
	if input.Schedule != nil && input.Type != nil {
		schedule, errResult := normalizeScheduleInput(*input.Type, *input.Schedule)
		if errResult != nil {
			return errResult, nil, nil
		}
		body["schedule"] = schedule
	}

	data, _ := json.Marshal(body)
	if callErr, err := doAPICallNoBody(s, "PATCH", fmt.Sprintf("%s/api/automations/%d", s.apiURL, input.AutomationID), http.StatusOK, data); callErr != nil || err != nil {
		return callErr, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Automation %d updated successfully.", input.AutomationID)},
		},
	}, nil, nil
}

func (s *Server) handleDeleteAutomation(_ context.Context, _ *mcp.CallToolRequest, input automationIDInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "delete_automation", "automation_id", input.AutomationID)

	if callErr, err := doAPICallNoBody(s, "DELETE", fmt.Sprintf("%s/api/automations/%d", s.apiURL, input.AutomationID), http.StatusNoContent, nil); callErr != nil || err != nil {
		return callErr, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Automation %d deleted successfully.", input.AutomationID)},
		},
	}, nil, nil
}

func (s *Server) handleRunAutomationNow(_ context.Context, _ *mcp.CallToolRequest, input automationIDInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "run_automation_now", "automation_id", input.AutomationID)

	if callErr, err := doAPICallNoBody(s, "POST", fmt.Sprintf("%s/api/automations/%d/run", s.apiURL, input.AutomationID), http.StatusAccepted, nil); callErr != nil || err != nil {
		return callErr, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Automation %d started.", input.AutomationID)},
		},
	}, nil, nil
}

type automationRunEntry struct {
	ID              int64  `json:"id"`
	TaskID          int64  `json:"task_id"`
	Status          string `json:"status"`
	ResponseText    string `json:"response_text"`
	ErrorText       string `json:"error_text"`
	StartedAt       string `json:"started_at"`
	FinishedAt      string `json:"finished_at"`
	Harness         string `json:"harness"`
	HarnessMetadata string `json:"harness_metadata"`
}

func (s *Server) handleListAutomationRuns(_ context.Context, _ *mcp.CallToolRequest, input listAutomationRunsInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "list_automation_runs", "automation_id", input.AutomationID)

	runs, callErr, err := doAPICall[[]automationRunEntry](s, "GET", fmt.Sprintf("%s/api/automations/%d/runs", s.apiURL, input.AutomationID), http.StatusOK, nil)
	if callErr != nil || err != nil {
		return callErr, nil, err
	}
	if len(*runs) == 0 {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: "No automation runs."},
			},
		}, nil, nil
	}

	var text strings.Builder
	for _, run := range *runs {
		fmt.Fprintf(&text, "- Run %d: %s started %s", run.ID, run.Status, run.StartedAt)
		if run.FinishedAt != "" {
			fmt.Fprintf(&text, ", finished %s", run.FinishedAt)
		}
		if run.Harness != "" {
			fmt.Fprintf(&text, ", harness: %s", run.Harness)
		}
		if run.HarnessMetadata != "" {
			fmt.Fprintf(&text, ", harness_metadata: %s", run.HarnessMetadata)
		}
		if run.ErrorText != "" {
			fmt.Fprintf(&text, ", error: %s", types.TruncateString(run.ErrorText, 120))
		}
		if run.ResponseText != "" {
			fmt.Fprintf(&text, ", response: %s", types.TruncateString(run.ResponseText, 120))
		}
		text.WriteString("\n")
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text.String()},
		},
	}, nil, nil
}

func (s *Server) handleGetAutomationRun(_ context.Context, _ *mcp.CallToolRequest, input getAutomationRunInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "get_automation_run", "automation_id", input.AutomationID, "run_id", input.RunID)

	runs, callErr, err := doAPICall[[]automationRunEntry](s, "GET", fmt.Sprintf("%s/api/automations/%d/runs", s.apiURL, input.AutomationID), http.StatusOK, nil)
	if callErr != nil || err != nil {
		return callErr, nil, err
	}
	for _, run := range *runs {
		if run.ID != input.RunID {
			continue
		}
		var text strings.Builder
		fmt.Fprintf(&text, "Automation run %d\n", run.ID)
		fmt.Fprintf(&text, "Automation: %d\n", run.TaskID)
		fmt.Fprintf(&text, "Status: %s\n", run.Status)
		fmt.Fprintf(&text, "Started: %s\n", run.StartedAt)
		if run.FinishedAt != "" {
			fmt.Fprintf(&text, "Finished: %s\n", run.FinishedAt)
		}
		if run.Harness != "" {
			fmt.Fprintf(&text, "Harness: %s\n", run.Harness)
		}
		if run.HarnessMetadata != "" {
			fmt.Fprintf(&text, "Harness metadata: %s\n", run.HarnessMetadata)
		}
		if run.ErrorText != "" {
			fmt.Fprintf(&text, "\nError:\n%s\n", run.ErrorText)
		}
		if run.ResponseText != "" {
			fmt.Fprintf(&text, "\nResponse:\n%s", run.ResponseText)
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: text.String()},
			},
		}, nil, nil
	}
	return errorResult(fmt.Sprintf("automation run %d not found", input.RunID)), nil, nil
}

func (s *Server) handleScheduleTask(_ context.Context, _ *mcp.CallToolRequest, input scheduleTaskInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "schedule_task", "schedule", input.Schedule, "type", input.Type, "prompt", input.Prompt)

	schedule, errResult := normalizeScheduleInput(input.Type, input.Schedule)
	if errResult != nil {
		return errResult, nil, nil
	}
	input.Schedule = schedule

	body := map[string]any{
		"channel_id":        s.channelID,
		"name":              input.Name,
		"description":       input.Description,
		"workdir":           input.Workdir,
		"schedule":          input.Schedule,
		"type":              input.Type,
		"prompt":            input.Prompt,
		"auto_delete_sec":   input.AutoDeleteSec,
		"worktree":          input.Worktree,
		"origin_branch":     input.OriginBranch,
		"update_before_run": input.UpdateBeforeRun,
	}
	if input.Harness != "" {
		body["harness"] = input.Harness
	}
	if input.HarnessProfile != "" {
		body["harness_profile"] = input.HarnessProfile
	}
	if input.Model != "" {
		body["model"] = input.Model
	}
	if input.TemplateName != "" {
		body["template_name"] = input.TemplateName
	}
	if input.WorkflowName != "" {
		body["workflow_name"] = input.WorkflowName
	}
	if input.WorkflowInputs != "" {
		body["workflow_inputs"] = input.WorkflowInputs
	}
	data, _ := json.Marshal(body)

	type taskResult struct {
		ID int64 `json:"id"`
	}
	result, errResult, err := doAPICall[taskResult](s, "POST", s.apiURL+"/api/tasks", http.StatusCreated, data)
	if errResult != nil || err != nil {
		return errResult, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Task scheduled successfully (ID: %d).", result.ID)},
		},
	}, nil, nil
}

func (s *Server) handleListTasks(_ context.Context, _ *mcp.CallToolRequest, _ listTasksInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "list_tasks", "channel_id", s.channelID)

	type taskEntry struct {
		ID              int64  `json:"id"`
		Name            string `json:"name"`
		Description     string `json:"description"`
		Workdir         string `json:"workdir"`
		Schedule        string `json:"schedule"`
		Type            string `json:"type"`
		Prompt          string `json:"prompt"`
		Enabled         bool   `json:"enabled"`
		NextRunAt       string `json:"next_run_at"`
		TemplateName    string `json:"template_name"`
		AutoDeleteSec   int    `json:"auto_delete_sec"`
		Worktree        bool   `json:"worktree"`
		OriginBranch    string `json:"origin_branch"`
		UpdateBeforeRun bool   `json:"update_before_run"`
		Running         bool   `json:"running"`
		WorkflowName    string `json:"workflow_name"`
		WorkflowInputs  string `json:"workflow_inputs"`
		Harness         string `json:"harness"`
		HarnessProfile  string `json:"harness_profile"`
		Model           string `json:"model"`
	}
	tasks, errResult, err := doAPICall[[]taskEntry](s, "GET", fmt.Sprintf("%s/api/tasks?channel_id=%s", s.apiURL, s.channelID), http.StatusOK, nil)
	if errResult != nil || err != nil {
		return errResult, nil, err
	}

	if len(*tasks) == 0 {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: "No scheduled tasks."},
			},
		}, nil, nil
	}

	var text strings.Builder
	for _, t := range *tasks {
		if t.WorkflowName != "" {
			fmt.Fprintf(&text, "- ID %d: workflow:%s (schedule: %s, type: %s, enabled: %v", t.ID, t.WorkflowName, t.Schedule, t.Type, t.Enabled)
			if t.WorkflowInputs != "" && t.WorkflowInputs != "{}" {
				fmt.Fprintf(&text, ", inputs: %s", t.WorkflowInputs)
			}
		} else {
			prompt := types.TruncateString(t.Prompt, 80)
			label := prompt
			if t.Name != "" {
				label = t.Name
			}
			if t.TemplateName != "" {
				fmt.Fprintf(&text, "- ID %d: %s (schedule: %s, type: %s, enabled: %v, template_name: %s", t.ID, label, t.Schedule, t.Type, t.Enabled, t.TemplateName)
			} else {
				fmt.Fprintf(&text, "- ID %d: %s (schedule: %s, type: %s, enabled: %v", t.ID, label, t.Schedule, t.Type, t.Enabled)
			}
		}
		if t.Description != "" {
			fmt.Fprintf(&text, ", description: %s", types.TruncateString(t.Description, 80))
		}
		if t.Workdir != "" {
			fmt.Fprintf(&text, ", workdir: %s", t.Workdir)
		}
		if t.AutoDeleteSec > 0 {
			fmt.Fprintf(&text, ", auto_delete: %ds", t.AutoDeleteSec)
		}
		if t.Harness != "" {
			fmt.Fprintf(&text, ", harness: %s", t.Harness)
		}
		if t.HarnessProfile != "" {
			fmt.Fprintf(&text, ", harness_profile: %s", t.HarnessProfile)
		}
		if t.Model != "" {
			fmt.Fprintf(&text, ", model: %s", t.Model)
		}
		if t.Running {
			text.WriteString(", running: true")
		}
		if t.Worktree {
			text.WriteString(", worktree: true")
			if t.OriginBranch != "" {
				fmt.Fprintf(&text, ", branch: %s", t.OriginBranch)
			}
			if t.UpdateBeforeRun {
				text.WriteString(", update_before_run: true")
			}
		}
		text.WriteString(")\n")
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text.String()},
		},
	}, nil, nil
}

func (s *Server) handleShowTask(_ context.Context, _ *mcp.CallToolRequest, input showTaskInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "show_task", "task_id", input.TaskID)

	type taskEntry struct {
		ID              int64  `json:"id"`
		Name            string `json:"name"`
		Description     string `json:"description"`
		Workdir         string `json:"workdir"`
		Schedule        string `json:"schedule"`
		Type            string `json:"type"`
		Prompt          string `json:"prompt"`
		Enabled         bool   `json:"enabled"`
		NextRunAt       string `json:"next_run_at"`
		TemplateName    string `json:"template_name"`
		AutoDeleteSec   int    `json:"auto_delete_sec"`
		Worktree        bool   `json:"worktree"`
		OriginBranch    string `json:"origin_branch"`
		UpdateBeforeRun bool   `json:"update_before_run"`
		Running         bool   `json:"running"`
		WorkflowName    string `json:"workflow_name"`
		WorkflowInputs  string `json:"workflow_inputs"`
		Harness         string `json:"harness"`
		HarnessProfile  string `json:"harness_profile"`
		Model           string `json:"model"`
	}
	task, errResult, err := doAPICall[taskEntry](s, "GET", fmt.Sprintf("%s/api/tasks/%d", s.apiURL, input.TaskID), http.StatusOK, nil)
	if errResult != nil || err != nil {
		return errResult, nil, err
	}

	status := "enabled"
	if !task.Enabled {
		status = "disabled"
	}

	var text strings.Builder
	fmt.Fprintf(&text, "Task %d\n", task.ID)
	if task.Name != "" {
		fmt.Fprintf(&text, "Name: %s\n", task.Name)
	}
	if task.Description != "" {
		fmt.Fprintf(&text, "Description: %s\n", task.Description)
	}
	fmt.Fprintf(&text, "Type: %s\n", task.Type)
	fmt.Fprintf(&text, "Schedule: %s\n", task.Schedule)
	fmt.Fprintf(&text, "Status: %s\n", status)
	fmt.Fprintf(&text, "Next run: %s\n", task.NextRunAt)
	if task.TemplateName != "" {
		fmt.Fprintf(&text, "Template: %s\n", task.TemplateName)
	}
	if task.AutoDeleteSec > 0 {
		fmt.Fprintf(&text, "Auto-delete: %ds\n", task.AutoDeleteSec)
	}
	if task.Harness != "" {
		fmt.Fprintf(&text, "Harness: %s\n", task.Harness)
	}
	if task.HarnessProfile != "" {
		fmt.Fprintf(&text, "Harness profile: %s\n", task.HarnessProfile)
	}
	if task.Model != "" {
		fmt.Fprintf(&text, "Model: %s\n", task.Model)
	}
	if task.Workdir != "" {
		fmt.Fprintf(&text, "Workdir: %s\n", task.Workdir)
	}
	if task.Running {
		fmt.Fprintf(&text, "Running: true\n")
	}
	fmt.Fprintf(&text, "Worktree: %v\n", task.Worktree)
	if task.OriginBranch != "" {
		fmt.Fprintf(&text, "Origin branch: %s\n", task.OriginBranch)
	}
	if task.UpdateBeforeRun {
		fmt.Fprintf(&text, "Update before run: true\n")
	}
	if task.WorkflowName != "" {
		fmt.Fprintf(&text, "Workflow: %s\n", task.WorkflowName)
		if task.WorkflowInputs != "" && task.WorkflowInputs != "{}" {
			fmt.Fprintf(&text, "Workflow inputs: %s\n", task.WorkflowInputs)
		}
	}
	if task.Prompt != "" {
		fmt.Fprintf(&text, "\nPrompt:\n%s", task.Prompt)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text.String()},
		},
	}, nil, nil
}

func (s *Server) handleCancelTask(_ context.Context, _ *mcp.CallToolRequest, input cancelTaskInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "cancel_task", "task_id", input.TaskID)

	if errResult, err := doAPICallNoBody(s, "DELETE", fmt.Sprintf("%s/api/tasks/%d", s.apiURL, input.TaskID), http.StatusNoContent, nil); errResult != nil || err != nil {
		return errResult, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Task %d cancelled successfully.", input.TaskID)},
		},
	}, nil, nil
}

func (s *Server) handleEditTask(_ context.Context, _ *mcp.CallToolRequest, input editTaskInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "edit_task", "task_id", input.TaskID)

	body := map[string]any{}
	if input.Schedule != nil {
		body["schedule"] = *input.Schedule
	}
	if input.Name != nil {
		body["name"] = *input.Name
	}
	if input.Description != nil {
		body["description"] = *input.Description
	}
	if input.Workdir != nil {
		body["workdir"] = *input.Workdir
	}
	if input.Type != nil {
		body["type"] = *input.Type
		// Manual tasks have no schedule; clear any prior value so the row
		// doesn't keep a stale cron/interval/once string.
		if *input.Type == "manual" {
			body["schedule"] = ""
		}
	}
	if input.Prompt != nil {
		body["prompt"] = *input.Prompt
	}
	if input.AutoDeleteSec != nil {
		body["auto_delete_sec"] = *input.AutoDeleteSec
	}
	if input.Worktree != nil {
		body["worktree"] = *input.Worktree
	}
	if input.OriginBranch != nil {
		body["origin_branch"] = *input.OriginBranch
	}
	if input.UpdateBeforeRun != nil {
		body["update_before_run"] = *input.UpdateBeforeRun
	}
	if input.WorkflowName != nil {
		body["workflow_name"] = *input.WorkflowName
	}
	if input.WorkflowInputs != nil {
		body["workflow_inputs"] = *input.WorkflowInputs
	}
	if input.Harness != nil {
		body["harness"] = *input.Harness
	}
	if input.HarnessProfile != nil {
		body["harness_profile"] = *input.HarnessProfile
	}
	if input.Model != nil {
		body["model"] = *input.Model
	}

	if len(body) == 0 {
		return errorResult("at least one field is required"), nil, nil
	}

	// Validate schedule when editing to once/interval type with a schedule
	if input.Schedule != nil && input.Type != nil {
		switch *input.Type {
		case "once":
			if _, err := time.Parse(time.RFC3339, *input.Schedule); err != nil {
				return errorResult(fmt.Sprintf("invalid schedule for type \"once\": must be RFC3339 (e.g. 2026-02-09T14:30:00Z): %v", err)), nil, nil
			}
		case "interval":
			if _, err := time.ParseDuration(*input.Schedule); err != nil {
				return errorResult(fmt.Sprintf("invalid schedule for type %q: must be a valid Go time.Duration (e.g. 5m, 1h, 24h): %v", *input.Type, err)), nil, nil
			}
		}
	}

	data, _ := json.Marshal(body)

	if errResult, err := doAPICallNoBody(s, "PATCH", fmt.Sprintf("%s/api/tasks/%d", s.apiURL, input.TaskID), http.StatusOK, data); errResult != nil || err != nil {
		return errResult, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Task %d updated successfully.", input.TaskID)},
		},
	}, nil, nil
}

func (s *Server) handleToggleTask(_ context.Context, _ *mcp.CallToolRequest, input toggleTaskInput) (*mcp.CallToolResult, any, error) {
	s.logger.Info("mcp tool call", "tool", "toggle_task", "task_id", input.TaskID, "enabled", input.Enabled)

	data, _ := json.Marshal(map[string]bool{
		"enabled": input.Enabled,
	})

	if errResult, err := doAPICallNoBody(s, "PATCH", fmt.Sprintf("%s/api/tasks/%d", s.apiURL, input.TaskID), http.StatusOK, data); errResult != nil || err != nil {
		return errResult, nil, err
	}

	state := "disabled"
	if input.Enabled {
		state = "enabled"
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf("Task %d %s.", input.TaskID, state)},
		},
	}, nil, nil
}
