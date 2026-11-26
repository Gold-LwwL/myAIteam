package executor

// NewCommandExecutor runs an arbitrary executable supplied by the request
// (custom command adapter). The API must restrict which commands are allowed
// before exposing this to untrusted callers.
func NewCommandExecutor() *ProcessExecutor {
	return NewProcessExecutor("COMMAND", "", nil)
}