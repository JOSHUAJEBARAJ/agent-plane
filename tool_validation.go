package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

func DecodeToolArguments(arguments string, target any) error {
	decoder := json.NewDecoder(strings.NewReader(arguments))

	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid tool arguments: %w", err)
	}

	return nil
}
