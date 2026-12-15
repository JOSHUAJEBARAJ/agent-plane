package agentplane

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const MaxToolArgumentSize = 8 * 1024 * 1024

func DecodeToolArguments(arguments string, target any) error {

	if len(arguments) > MaxToolArgumentSize {
		return fmt.Errorf("tool arguments exceed size limit")
	}

	arguments = strings.TrimSpace(arguments)
	if !strings.HasPrefix(arguments, "{") {
		return fmt.Errorf("tool arguments must be a JSON object")
	}
	decoder := json.NewDecoder(strings.NewReader(arguments))

	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid tool arguments: %w", err)
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("unexpected trailing JSON data")
	}

	return nil
}
