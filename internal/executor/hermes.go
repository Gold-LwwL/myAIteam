package executor

// NewHermesExecutor adapts the Hermes Agent CLI. The flag set was verified
// against the installed version's --help: "-z PROMPT" passes a prompt.
func NewHermesExecutor() *ProcessExecutor {
	return NewProcessExecutor("HERMES", "hermes", func(req ExecutionRequest) []string {
		prompt := req.Prompt
		if prompt == "" {
			prompt = req.Command
		}
		args := []string{"-z"}
		if prompt != "" {
			args = append(args, prompt)
		}
		return args
	})
}