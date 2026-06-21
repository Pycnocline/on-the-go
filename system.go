package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
)

type commandResult struct {
	Display string
	Stdout  string
	Stderr  string
	Code    int
}

func effectiveUID() int {
	return os.Geteuid()
}

func isRoot() bool {
	return runtime.GOOS != "windows" && os.Geteuid() == 0
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func runCommand(ctx context.Context, name string, args ...string) (commandResult, error) {
	return runCommandWithInput(ctx, "", name, args...)
}

func runCommandWithInput(ctx context.Context, input string, name string, args ...string) (commandResult, error) {
	display := joinCommand(name, args)
	cmd := exec.CommandContext(ctx, name, args...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := commandResult{
		Display: display,
		Stdout:  stdout.String(),
		Stderr:  stderr.String(),
		Code:    exitCode(err),
	}
	if err != nil {
		return result, fmt.Errorf("%s failed: %w%s", display, err, stderrSuffix(result.Stderr))
	}
	return result, nil
}

func runPrivilegedCommand(ctx context.Context, password string, name string, args ...string) (commandResult, error) {
	actualName, actualArgs, stdin := privilegedInvocation(password, name, args...)
	result, err := runCommandWithInput(ctx, stdin, actualName, actualArgs...)
	result.Display = displayPrivilegedCommand(name, args...)
	return result, err
}

func runPrivilegedShell(ctx context.Context, password string, script string) (commandResult, error) {
	if isRoot() {
		return runCommand(ctx, "sh", "-c", script)
	}
	actualName, actualArgs, stdin := privilegedInvocation(password, "sh", "-c", script)
	result, err := runCommandWithInput(ctx, stdin, actualName, actualArgs...)
	result.Display = "sudo sh -c " + shellQuote(script)
	return result, err
}

func privilegedInvocation(password string, name string, args ...string) (string, []string, string) {
	if isRoot() || runtime.GOOS == "windows" {
		return name, args, ""
	}
	sudoArgs := []string{"-n", name}
	stdin := ""
	if strings.TrimSpace(password) != "" {
		sudoArgs = []string{"-S", "-p", "", name}
		stdin = password + "\n"
	}
	sudoArgs = append(sudoArgs, args...)
	return "sudo", sudoArgs, stdin
}

func displayPrivilegedCommand(name string, args ...string) string {
	if isRoot() || runtime.GOOS == "windows" {
		return joinCommand(name, args)
	}
	return "sudo " + joinCommand(name, args)
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok {
			return status.ExitStatus()
		}
	}
	return -1
}

func stderrSuffix(stderr string) string {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return ""
	}
	return ": " + stderr
}

func joinCommand(name string, args []string) string {
	parts := []string{name}
	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}
	return strings.Join(parts, " ")
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	if strings.IndexFunc(value, func(r rune) bool {
		return !(r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == '=' ||
			(r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'))
	}) == -1 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func appendCommandLog(logs *[]OperationLog, title string, result commandResult, ok bool) {
	output := strings.TrimSpace(strings.TrimSpace(result.Stdout) + "\n" + strings.TrimSpace(result.Stderr))
	*logs = append(*logs, OperationLog{
		Title:   title,
		Command: result.Display,
		Output:  output,
		OK:      ok,
	})
}

func appendMessageLog(logs *[]OperationLog, title string, message string, ok bool) {
	*logs = append(*logs, OperationLog{
		Title:  title,
		Output: strings.TrimSpace(message),
		OK:     ok,
	})
}
