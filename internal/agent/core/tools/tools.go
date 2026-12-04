package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	fantasy "charm.land/fantasy"
	"github.com/biisal/bai/internal/config"
	broker "github.com/biisal/bai/internal/pubsub"
	"github.com/biisal/bai/internal/skills"
)

const (
	ReadFileName  = "read"
	WriteFileName = "write_file"
	EditFileName  = "edit_file"
	BashName      = "bash"
	AskUserName   = "ask_user"
)

type readFileInput struct {
	Path   string `json:"path"`
	Offset *int64 `json:"offset,omitempty"`
	Limit  *int64 `json:"limit,omitempty"`
}

type writeFileInput struct {
	Path    string `json:"path"`
	Purpose string `json:"purpose"`
	Content string `json:"content"`
}

type editEntry struct {
	OldText string `json:"old_text"`
	Purpose string `json:"purpose"`
	NewText string `json:"new_text"`
}

type editFileInput struct {
	Path    string      `json:"path"`
	Purpose string      `json:"purpose"`
	Edits   []editEntry `json:"edits"`
}

type bashInput struct {
	Command string `json:"command"`
	Purpose string `json:"purpose"`
	Timeout *int   `json:"timeout,omitempty"`
}

type AskInput struct {
	Question string   `json:"question"`
	Choices  []string `json:"choices"`
}

type toolSet struct {
	broker broker.Service
	// toolsPath is the configured custom tools manifest path (plugins_path).
	toolsPath string
}

// fillInternalTool resolves the placeholders internal skills use for the
// user's configured tools manifest, so the agent never guesses the location.
func (t *toolSet) fillInternalTool(content string) string {
	manifest := t.toolsPath
	if abs, err := filepath.Abs(manifest); err == nil && manifest != "" {
		manifest = abs
	}
	return strings.NewReplacer(
		"{{tools_manifest}}", manifest,
		"{{tools_dir}}", filepath.Dir(manifest),
		"{{themes_dir}}", config.ThemeConfigDir(),
	).Replace(content)
}

func (t *toolSet) readFile(ctx context.Context, input readFileInput, _ fantasy.ToolCall) (fantasy.ToolResponse, error) {
	tool, ok := skills.GetInternalTool(input.Path)
	if ok {
		return fantasy.NewTextResponse(t.fillInternalTool(tool)), nil
	}

	var offset, limit int64
	if input.Offset != nil {
		offset = *input.Offset
	}
	if input.Limit != nil {
		limit = *input.Limit
	}
	t.broker.Publish(ctx, broker.Message{
		Type:       broker.EventToolFileReading,
		Text:       fmt.Sprintf("read:%s:%d:%d", input.Path, offset, limit),
		IsComplete: true,
	})
	content, err := ReadFile(input.Path, offset, limit)
	if err != nil {
		return fantasy.NewTextErrorResponse(err.Error()), nil
	}
	return fantasy.NewTextResponse(content), nil
}

func (t *toolSet) writeFile(
	ctx context.Context,
	input writeFileInput,
	_ fantasy.ToolCall,
) (fantasy.ToolResponse, error) {
	t.broker.Publish(ctx, broker.Message{
		Type:       broker.EventToolFileWriting,
		Text:       fmt.Sprintf("write:%s", input.Path),
		IsComplete: true,
	})
	if err := WriteFile(ctx, input.Path, input.Content); err != nil {
		return fantasy.NewTextErrorResponse(err.Error()), nil
	}
	return fantasy.NewTextResponse(
		fmt.Sprintf("Successfully wrote %d bytes to %s", len(input.Content), input.Path),
	), nil
}

func (t *toolSet) editFile(ctx context.Context, input editFileInput, _ fantasy.ToolCall) (fantasy.ToolResponse, error) {
	t.broker.Publish(ctx, broker.Message{
		Type:       broker.EventToolFileWriting,
		Text:       fmt.Sprintf("edit:%s", input.Path),
		IsComplete: true,
	})
	edits := make([]Edit, len(input.Edits))
	for i, e := range input.Edits {
		edits[i] = Edit(e)
	}
	if err := EditFile(ctx, input.Path, edits); err != nil {
		return fantasy.NewTextErrorResponse(err.Error()), nil
	}
	return fantasy.NewTextResponse(fmt.Sprintf("Successfully replaced %d block(s) in %s", len(edits), input.Path)), nil
}

func (t *toolSet) bash(ctx context.Context, input bashInput, _ fantasy.ToolCall) (
	fantasy.ToolResponse, error,
) {
	t.broker.Publish(ctx, broker.Message{
		Type:       broker.EventToolBash,
		Text:       input.Command,
		IsComplete: true,
	})
	out, err := executeBash(ctx, input.Command, input.Timeout)
	if err != nil {
		return fantasy.NewTextErrorResponse(err.Error()), nil
	}
	return fantasy.NewTextResponse(out), nil
}

func (t *toolSet) askUser(ctx context.Context, input AskInput, _ fantasy.ToolCall) (
	fantasy.ToolResponse, error,
) {
	t.broker.Publish(ctx, broker.Message{
		Type:       broker.EventAgentAsk,
		Data:       input,
		IsComplete: true,
	})
	return fantasy.NewTextResponse("Asked now wait for user response"), nil
}

func PurposeFromToolCall(name, input string) string {
	var purpose string
	decode := func(v any) bool {
		return json.Unmarshal([]byte(input), v) == nil
	}
	switch name {
	case WriteFileName:
		var in writeFileInput
		if decode(&in) {
			purpose = in.Purpose
		}
	case EditFileName:
		var in editFileInput
		if decode(&in) {
			purpose = in.Purpose
		}
	case BashName:
		var in bashInput
		if decode(&in) {
			purpose = in.Purpose
		}
	}
	return strings.TrimSpace(purpose)
}

func NewTools(b broker.Service, customToolsFilePath string) []fantasy.AgentTool {
	ts := &toolSet{broker: b, toolsPath: customToolsFilePath}
	tools := []fantasy.AgentTool{
		fantasy.NewAgentTool(
			ReadFileName,
			"Read a file from the filesystem using path, offset, and limit",
			ts.readFile,
		),
		fantasy.NewAgentTool(
			WriteFileName,
			"Write content to a file. Creates the file if it doesn't exist, overwrites if it does. Automatically creates parent directories.",
			ts.writeFile,
		),
		fantasy.NewAgentTool(
			EditFileName,
			"Edit a file using exact text replacement. Each edit's old_text must be a unique, non-overlapping match in the original file and is replaced with new_text. Provide multiple edits in one call to change several locations at once.",
			ts.editFile,
		),
		fantasy.NewAgentTool(
			BashName,
			"Execute a bash command in the current working directory. Returns combined stdout and stderr, and the exit code when non-zero. Output is truncated to the last 2000 lines or 256KB. Optionally provide a timeout in seconds, after which the command is killed.",
			ts.bash,
		),
		fantasy.NewAgentTool(AskUserName, "ask user anything with MCQ", ts.askUser),
	}
	customTools, err := parseTooolsByPath(customToolsFilePath)
	if err != nil {
		slog.Warn("NewTools() =", "error", err)
		return tools
	}
	for _, tool := range customTools {
		tools = append(tools, ts.makeToolFromCustomTools(tool))
	}
	return tools
}
