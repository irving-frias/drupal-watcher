package adapters

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/irving-frias/drupal-watcher/pkg/core"
)

const commandLintMaxErrorLength = 500

// CommandLintChecker runs a user-configured lint command for a file.
// The command is executed from the project root. If the command contains the
// {file} placeholder it is replaced with the file path; otherwise the file
// path is appended as the final argument.
type CommandLintChecker struct {
	command string
	root    string
}

func NewCommandLintChecker(command, root string) *CommandLintChecker {
	return &CommandLintChecker{command: strings.TrimSpace(command), root: root}
}

func (c *CommandLintChecker) Lint(filePath string) *core.LintResult {
	return c.LintContext(context.Background(), filePath)
}

func (c *CommandLintChecker) LintContext(ctx context.Context, filePath string) *core.LintResult {
	if err := ctx.Err(); err != nil {
		return &core.LintResult{File: filePath, Error: err.Error()}
	}

	tokens, err := SplitCommand(c.command)
	if err != nil {
		return &core.LintResult{File: filePath, Error: err.Error()}
	}
	if len(tokens) == 0 {
		return &core.LintResult{File: filePath, Error: "empty lint command"}
	}

	binary, ok := ResolveCommandBinary(tokens[0], c.root)
	if !ok {
		return &core.LintResult{File: filePath, Error: "lint command not found: " + tokens[0]}
	}

	args := make([]string, 0, len(tokens))
	replaced := false
	for _, token := range tokens[1:] {
		if strings.Contains(token, "{file}") {
			replaced = true
			token = strings.ReplaceAll(token, "{file}", filePath)
		}
		args = append(args, token)
	}
	if !replaced {
		args = append(args, filePath)
	}

	cmd := exec.CommandContext(ctx, binary, args...)
	if c.root != "" {
		cmd.Dir = c.root
	}
	// Bound how long Wait blocks on inherited stdout/stderr pipes after the
	// command is cancelled or exits, so wrapper scripts with child processes
	// cannot delay timeout handling indefinitely.
	cmd.WaitDelay = 500 * time.Millisecond
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}

	msg := strings.TrimSpace(string(out))
	if ctxErr := ctx.Err(); ctxErr != nil {
		msg = strings.TrimSpace(msg + "\n" + ctxErr.Error())
	}
	if msg == "" {
		msg = err.Error()
	}
	if len(msg) > commandLintMaxErrorLength {
		msg = msg[:commandLintMaxErrorLength] + "..."
	}
	return &core.LintResult{File: filePath, Error: msg}
}

// SplitCommand splits a command line into arguments, honoring single and
// double quotes as well as backslash escapes.
func SplitCommand(command string) ([]string, error) {
	var (
		args    []string
		current strings.Builder
		quote   rune
		escaped bool
		started bool
	)

	for _, r := range command {
		if escaped {
			current.WriteRune(r)
			started = true
			escaped = false
			continue
		}

		switch {
		case quote != 0:
			if r == quote {
				quote = 0
				continue
			}
			if r == '\\' && quote == '"' {
				escaped = true
				continue
			}
			current.WriteRune(r)
			started = true
		case r == '\\':
			escaped = true
			started = true
		case r == '\'' || r == '"':
			quote = r
			started = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if started {
				args = append(args, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}

	if quote != 0 {
		return nil, errors.New("unterminated quote in command")
	}
	if escaped {
		return nil, errors.New("trailing backslash in command")
	}
	if started {
		args = append(args, current.String())
	}
	return args, nil
}

// ResolveCommandBinary resolves an executable referenced by a lint command.
// Relative paths are resolved against the project root and its parent (for
// Composer projects where the Drupal root lives in a subdirectory), then the
// current working directory. Bare names are looked up in PATH.
func ResolveCommandBinary(name, root string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}

	if filepath.IsAbs(name) {
		if info, err := os.Stat(name); err == nil && !info.IsDir() {
			return name, true
		}
		return "", false
	}

	if strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		var candidates []string
		if root != "" {
			candidates = append(candidates, filepath.Join(root, name))
			parent := filepath.Dir(root)
			if parent != root {
				candidates = append(candidates, filepath.Join(parent, name))
			}
		}
		if abs, err := filepath.Abs(name); err == nil {
			candidates = append(candidates, abs)
		}
		for _, candidate := range candidates {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				if abs, err := filepath.Abs(candidate); err == nil {
					return abs, true
				}
				return candidate, true
			}
		}
		return "", false
	}

	if p, err := exec.LookPath(name); err == nil {
		return p, true
	}
	return "", false
}
