package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ask runs the Claude Code CLI once in print mode, logged in with CLAUDE_CODE_OAUTH_TOKEN (from `claude setup-token`,
// i.e. the Pro subscription, no API billing). No tools are allowed: it only reads the prompt and answers.
func ask(ctx context.Context, model, system, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	bin := os.Getenv("CLAUDE_BIN")
	if bin == "" {
		bin = "claude"
	}
	cmd := exec.CommandContext(ctx, bin, "-p", "--output-format", "json", "--model", model,
		"--no-session-persistence", "--tools", "", "--system-prompt", system)
	cmd.Dir = os.TempDir() // no project files, no CLAUDE.md picked up
	cmd.Stdin = strings.NewReader(prompt)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil && out.Len() == 0 {
		return "", fmt.Errorf("claude: %v: %s", err, strings.TrimSpace(errb.String()))
	}
	var r struct {
		IsError bool   `json:"is_error"`
		Result  string `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		return "", fmt.Errorf("claude: unreadable output: %.200s", out.String())
	}
	if r.IsError {
		return "", fmt.Errorf("claude: %s", r.Result) // e.g. "Invalid API key" / usage limit reached
	}
	return r.Result, nil
}

// extractJSON pulls the outermost JSON value out of an answer that may be wrapped in prose or a code fence.
func extractJSON(s, open, close string) (string, error) {
	i, j := strings.Index(s, open), strings.LastIndex(s, close)
	if i < 0 || j < i {
		return "", errors.New("no JSON in answer")
	}
	return s[i : j+1], nil
}
