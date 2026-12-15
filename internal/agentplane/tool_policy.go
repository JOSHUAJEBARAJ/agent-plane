package agentplane

type ExecutionMode string

const (
	ModeReadOnly ExecutionMode = "read_only"
	ModeBuilder  ExecutionMode = "builder"
)

func IsToolAllowed(mode ExecutionMode, toolName string) bool {
	switch mode {

	case ModeReadOnly:
		switch toolName {
		case "read_file",
			"list_files",
			"get_current_time",
			"add":
			return true
		default:
			return false
		}

	case ModeBuilder:
		switch toolName {
		case "read_file",
			"list_files",
			"get_current_time",
			"add",
			"write_file",
			"execute_command",
			"start_background_command",
			"expose_port",
			"register_artifact":
			return true
		default:
			return false
		}

	default:
		return false
	}
}
