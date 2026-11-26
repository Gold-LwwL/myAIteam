package executor

// NewCodexExecutor adapts the Codex CLI. The flag set was verified against the
// installed version's --help: "codex exec [OPTIONS] [PROMPT]" runs Codex
// non-interactively.
func NewCodexExecutor() *ProcessExecutor {
	return NewProcessExecutor("CODEX", "codex", func(req ExecutionRequest) []string {
		prompt := req.Prompt
		if prompt == "" {
			prompt = req.Command
		}
		args := []string{"exec"}
		if prompt != "" {
			args = append(args, prompt)
		}
		return args
	})
}