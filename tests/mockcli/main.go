// Command mockcli is a deterministic stand-in for Claude Code / Codex /
// Hermes in integration tests. It is launched through the real COMMAND
// executor adapter and reads the task context the dispatcher passes in
// PROJECTCENTER_TASK_CONTEXT (JSON).
//
// Behavior is selected by markers in the task description:
//
//	MOCK_FAIL           print stderr and exit 2
//	MOCK_CRASH          print stderr and exit 3
//	MOCK_SLEEP_MS=NNN   sleep NNN milliseconds before finishing
//	MOCK_STDERR         write a line to stderr
//	MOCK_OUTPUT=text    write "text" to stdout
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	raw := os.Getenv("PROJECTCENTER_TASK_CONTEXT")
	fmt.Println("MOCK_CLI_STARTED")

	ctx := map[string]any{}
	task := map[string]any{}
	description := ""
	dependencies := 0
	history := 0
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &ctx)
		if t, ok := ctx["task"].(map[string]any); ok {
			task = t
		}
		description, _ = task["description"].(string)
		if deps, ok := ctx["dependencies"].([]any); ok {
			dependencies = len(deps)
		}
		if execs, ok := ctx["execution_history"].([]any); ok {
			history = len(execs)
		}
	}

	fmt.Printf("MOCK_TASK_ID=%v\n", task["id"])
	fmt.Printf("MOCK_TASK_TITLE=%v\n", task["title"])
	fmt.Printf("MOCK_DESCRIPTION=%s\n", description)
	fmt.Printf("MOCK_DEPENDENCIES=%d\n", dependencies)
	fmt.Printf("MOCK_HISTORY=%d\n", history)

	if strings.Contains(description, "MOCK_STDERR") {
		fmt.Fprintln(os.Stderr, "mock stderr output")
	}
	if ms := markerInt(description, "MOCK_SLEEP_MS="); ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
	if out := markerValue(description, "MOCK_OUTPUT="); out != "" {
		fmt.Println(out)
	}
	if strings.Contains(description, "MOCK_FAIL") {
		fmt.Fprintln(os.Stderr, "mock failure requested")
		os.Exit(2)
	}
	if strings.Contains(description, "MOCK_CRASH") {
		fmt.Fprintln(os.Stderr, "mock crash requested")
		os.Exit(3)
	}

	fmt.Println("MOCK_CLI_DONE")
}

// markerInt finds "marker" in text and parses the integer that follows it.
func markerInt(text, marker string) int {
	value := markerValue(text, marker)
	if value == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.Fields(value)[0])
	if err != nil {
		return 0
	}
	return n
}

// markerValue returns the text that follows marker up to the end of the line.
func markerValue(text, marker string) string {
	idx := strings.Index(text, marker)
	if idx < 0 {
		return ""
	}
	rest := text[idx+len(marker):]
	if newline := strings.IndexByte(rest, '\n'); newline >= 0 {
		rest = rest[:newline]
	}
	return strings.TrimSpace(rest)
}
