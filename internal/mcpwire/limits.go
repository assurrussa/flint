// Package mcpwire shares the stdio size limits without depending on the MCP SDK.
package mcpwire

import (
	"encoding/json"
	"errors"
)

const (
	MaxInput  = 64 << 10
	MaxResult = 256 << 10
)

var ErrResultTooLarge = errors.New("flint: MCP result too large")

// CheckResult accounts for both the structured output and the JSON string
// returned in text content. Leave room for the SDK envelope and metadata.
// The adapter also measures the final serialized tool result.
func CheckResult(value any) error {
	const envelope = 256
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(body)*2+envelope > MaxResult {
		return ErrResultTooLarge
	}
	text, err := json.Marshal(string(body))
	if err != nil {
		return err
	}
	if len(body)+len(text)+envelope > MaxResult {
		return ErrResultTooLarge
	}
	return nil
}
