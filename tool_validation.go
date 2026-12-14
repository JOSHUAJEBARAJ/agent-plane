package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func DecodeToolArguments(arguments string, target any) error {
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
