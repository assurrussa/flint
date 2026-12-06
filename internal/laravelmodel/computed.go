package laravelmodel

import (
	"fmt"
	"strings"

	"github.com/assurrussa/flint/resource"
)

func appendComputedFields[T any](fields []resource.Field, computed []resource.ComputedField[T]) ([]resource.Field, error) {
	if len(computed) == 0 {
		return fields, nil
	}
	keys := make(map[string]bool, len(fields)+len(computed))
	for _, field := range fields {
		keys[field.Key] = true
	}
	for _, field := range computed {
		if !publicKey.MatchString(field.Key) || keys[field.Key] {
			return nil, fmt.Errorf("computed field %q must have a unique public key", field.Key)
		}
		if strings.TrimSpace(field.Label) == "" || field.Value == nil {
			return nil, fmt.Errorf("computed field %q requires a label and value callback", field.Key)
		}
		keys[field.Key] = true
		fields = append(fields, resource.Field{Key: field.Key, Label: field.Label, Kind: resource.Text, Read: true})
	}
	return fields, nil
}
