package laravelmodel

import (
	"encoding/base64"
	"encoding/json"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

const (
	invalidFileCode     = "invalid_file"
	invalidFileMessage  = "Upload a valid file."
	fileTooLargeCode    = "file_too_large"
	fileTooLargeMessage = "File exceeds the maximum allowed size."
	defaultActionBytes  = int64(5 << 20)
)

func (b binding) actionFileLimits() (int64, []string) {
	maxBytes := defaultActionBytes
	var allowed []string
	if b.field.ActionFile != nil {
		if b.field.ActionFile.MaxBytes > 0 {
			maxBytes = b.field.ActionFile.MaxBytes
		}
		allowed = b.field.ActionFile.MediaTypes
	}
	return maxBytes, allowed
}

func (b binding) decodeActionFileRaw(trimmed []byte, operation resource.Operation) (any, fieldProblem) {
	var payload struct {
		Name        string `json:"name"`
		ContentType string `json:"contentType"`
		DataBase64  string `json:"dataBase64"`
		Data        []byte `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &payload); err != nil {
		return nil, fieldProblem{code: invalidFileCode, message: invalidFileMessage}
	}
	maxBytes, _ := b.actionFileLimits()
	data := payload.Data
	if int64(len(data)) > maxBytes {
		return nil, fieldProblem{code: fileTooLargeCode, message: fileTooLargeMessage}
	}
	if len(data) == 0 && payload.DataBase64 != "" {
		rawB64 := strings.TrimSpace(payload.DataBase64)
		estLen := base64.StdEncoding.DecodedLen(len(rawB64))
		switch {
		case strings.HasSuffix(rawB64, "=="):
			estLen -= 2
		case strings.HasSuffix(rawB64, "="):
			estLen--
		}
		if int64(estLen) > maxBytes {
			return nil, fieldProblem{code: fileTooLargeCode, message: fileTooLargeMessage}
		}
		decoded, err := base64.StdEncoding.DecodeString(rawB64)
		if err != nil {
			return nil, fieldProblem{code: invalidFileCode, message: "Invalid file encoding."}
		}
		data = decoded
	}
	return b.validateActionFileValue(resource.ActionFileValue{
		Name:        strings.TrimSpace(payload.Name),
		ContentType: strings.TrimSpace(payload.ContentType),
		Data:        data,
	}, operation)
}

func (b binding) decodeActionFileGoValue(input any, operation resource.Operation) (any, fieldProblem) {
	switch v := input.(type) {
	case nil:
		if b.field.Required || !b.field.Nullable {
			return nil, missingValueProblem()
		}
		return reflect.Zero(b.typ).Interface(), fieldProblem{}
	case resource.ActionFileValue:
		return b.validateActionFileValue(v, operation)
	case *resource.ActionFileValue:
		if v == nil {
			if b.field.Required || !b.field.Nullable {
				return nil, missingValueProblem()
			}
			return reflect.Zero(b.typ).Interface(), fieldProblem{}
		}
		return b.validateActionFileValue(*v, operation)
	case map[string]any:
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, fieldProblem{code: invalidFileCode, message: invalidFileMessage}
		}
		return b.decodeActionFileRaw(raw, operation)
	default:
		return nil, fieldProblem{code: invalidFileCode, message: invalidFileMessage}
	}
}

func validActionFilename(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

func isSafePlainTextMediaType(mediaType string) bool {
	switch mediaType {
	case "text/plain", "text/csv", "text/markdown", "text/tab-separated-values",
		"application/json", "application/x-ndjson":
		return true
	default:
		return false
	}
}

func (b binding) validateActionFileValue(val resource.ActionFileValue, operation resource.Operation) (any, fieldProblem) {
	if val.Name == "" && len(val.Data) == 0 {
		if b.field.Required {
			return nil, requiredFieldProblem()
		}
		return reflect.Zero(b.typ).Interface(), fieldProblem{}
	}
	if !validActionFilename(val.Name) {
		return nil, fieldProblem{code: "invalid_file", message: "Provide a valid file name."}
	}
	maxBytes, allowed := b.actionFileLimits()
	if int64(len(val.Data)) > maxBytes {
		return nil, fieldProblem{code: fileTooLargeCode, message: fileTooLargeMessage}
	}
	detected := http.DetectContentType(val.Data)
	detectedType, _, _ := mime.ParseMediaType(detected)
	effectiveType := detectedType
	if claimedType, _, err := mime.ParseMediaType(val.ContentType); err == nil && claimedType != "" {
		// http.DetectContentType sniffs all plain UTF-8 text as text/plain; only
		// allow narrowing plain text to safe non-executable text subtypes.
		if detectedType == "text/plain" && isSafePlainTextMediaType(claimedType) {
			effectiveType = claimedType
		}
	}
	if len(allowed) > 0 && !slices.Contains(allowed, effectiveType) {
		return nil, fieldProblem{code: "invalid_file_type", message: "File type is not allowed."}
	}
	val.ContentType = effectiveType
	val.Data = slices.Clone(val.Data)
	return b.wrapExtra(reflect.ValueOf(val), operation), fieldProblem{}
}
