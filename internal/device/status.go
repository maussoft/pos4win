package device

// Windows PRINTER_STATUS_* flags mapped to status names and severities.
var printerFlags = []struct {
	bit      uint32
	text     string
	severity string
}{
	{0x00000002, "ERROR", "FATAL"},
	{0x00000008, "PAPER_JAM", "FATAL"},
	{0x00000080, "OFFLINE", "FATAL"},
	{0x00001000, "NOT_AVAILABLE", "FATAL"},
	{0x00040000, "NO_TONER", "FATAL"},
	{0x00080000, "PAGE_PUNT", "FATAL"},
	{0x00200000, "OUT_OF_MEMORY", "FATAL"},
	{0x00000001, "PAUSED", "WARN"},
	{0x00000010, "PAPER_OUT", "WARN"},
	{0x00000040, "PAPER_PROBLEM", "WARN"},
	{0x00000004, "PENDING_DELETION", "WARN"},
	{0x00000800, "OUTPUT_BIN_FULL", "WARN"},
	{0x00020000, "TONER_LOW", "WARN"},
	{0x00100000, "USER_INTERVENTION", "WARN"},
	{0x00400000, "DOOR_OPEN", "WARN"},
	{0x00800000, "SERVER_UNKNOWN", "WARN"},
	{0x00000020, "MANUAL_FEED", "INFO"},
	{0x00000100, "IO_ACTIVE", "INFO"},
	{0x00000200, "BUSY", "INFO"},
	{0x00000400, "PRINTING", "INFO"},
	{0x00002000, "WAITING", "INFO"},
	{0x00004000, "PROCESSING", "INFO"},
	{0x00008000, "INITIALIZING", "INFO"},
	{0x00010000, "WARMING_UP", "INFO"},
	{0x01000000, "POWER_SAVE", "INFO"},
}

// PrinterStates expands a PRINTER_STATUS bit mask; 0 is OK.
func PrinterStates(status uint32) []State {
	if status == 0 {
		return []State{{EventType: "PRINTER", StatusText: "OK", Severity: "INFO"}}
	}
	var out []State
	for _, f := range printerFlags {
		if status&f.bit != 0 {
			out = append(out, State{EventType: "PRINTER", StatusText: f.text, Severity: f.severity, StatusCode: int64(f.bit)})
		}
	}
	if len(out) == 0 {
		out = append(out, State{EventType: "PRINTER", StatusText: "UNMAPPED", Severity: "FATAL", StatusCode: int64(status)})
	}
	return out
}

// Windows JOB_STATUS_* flags, most significant first.
var jobFlags = []struct {
	bit      uint32
	text     string
	severity string
}{
	{0x00000002, "ERROR", "ERROR"},
	{0x00000020, "OFFLINE", "ERROR"},
	{0x00000100, "DELETED", "INFO"},
	{0x00000004, "DELETING", "INFO"},
	{0x00000040, "PAPEROUT", "WARN"},
	{0x00000400, "USER_INTERVENTION", "WARN"},
	{0x00000800, "RESTART", "WARN"},
	{0x00001000, "COMPLETE", "INFO"},
	{0x00000080, "PRINTED", "INFO"},
	{0x00000010, "PRINTING", "INFO"},
	{0x00000008, "SPOOLING", "INFO"},
	{0x00000001, "PAUSED", "INFO"},
	{0x00002000, "RETAINED", "INFO"},
	{0x00004000, "RENDERING_LOCALLY", "INFO"},
	{0x00000200, "BLOCKED_DEVQ", "WARN"},
}

// JobState maps a JOB_STATUS mask to a single status; 0 means queued.
func JobState(status uint32) State {
	if status == 0 {
		return State{EventType: "JOB", StatusText: "SCHEDULED", Severity: "INFO"}
	}
	for _, f := range jobFlags {
		if status&f.bit != 0 {
			text := f.text
			if text == "PRINTED" {
				text = "COMPLETE"
			}
			if text == "BLOCKED_DEVQ" {
				text = "USER_INTERVENTION"
			}
			return State{EventType: "JOB", StatusText: text, Severity: f.severity, StatusCode: int64(status)}
		}
	}
	return State{EventType: "JOB", StatusText: "UNMAPPED", Severity: "FATAL", StatusCode: int64(status)}
}
