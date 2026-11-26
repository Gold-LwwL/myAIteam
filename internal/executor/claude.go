package executor

// NewClaudeExecutor adapts the Claude Code CLI. The flag set was verified
// against the installed version's --help: -p/--print selects non-interactive
// output and the prompt may be passed positionally.
func NewClaudeExecutor() *ProcessExecutor {
	return NewProcessExecutor("CLAUDE_CODE", "claude", func(req ExecutionRequest) []string {
		prompt := req.Prompt
		if prompt == "" {
			prompt = req.Command
		}
		args := []string{"-p"}
		if prompt != "" {
			args = append(args, prompt)
		}
		args = append(args, "--output-format", "json")
		return args
	})
}