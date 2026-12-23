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
	invalidFileCode    = "invalid_file"
	invalidFileMessage = "Upload a valid file."
)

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
	data := payload.Data
	if len(data) == 0 && payload.DataBase64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(payload.DataBase64)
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

func (b binding) validateActionFileValue(val resource.ActionFileValue, operation resource.Operation) (any, fieldProblem) {
	if val.Name == "" && len(val.Data) == 0 {
		if b.field.Required {
			return nil, requiredFieldProblem()
		}
		return reflect.Zero(b.typ).Interface(), fieldProblem{}
	}
	if val.Name == "" || strings.ContainsAny(val.Name, "/\\\x00") {
		return nil, fieldProblem{code: "invalid_file", message: "Provide a valid file name."}
	}
	maxBytes := int64(5 << 20)
	var allowed []string
	if b.field.ActionFile != nil {
		if b.field.ActionFile.MaxBytes > 0 {
			maxBytes = b.field.ActionFile.MaxBytes
		}
		allowed = b.field.ActionFile.MediaTypes
	}
	if int64(len(val.Data)) > maxBytes {
		return nil, fieldProblem{code: "file_too_large", message: "File exceeds the maximum allowed size."}
	}
	detected := http.DetectContentType(val.Data)
	if val.ContentType == "" {
		val.ContentType = detected
	}
	if len(allowed) > 0 {
		mediaType, _, _ := mime.ParseMediaType(val.ContentType)
		detectedType, _, _ := mime.ParseMediaType(detected)
		if !slices.Contains(allowed, mediaType) && !slices.Contains(allowed, detectedType) {
			return nil, fieldProblem{code: "invalid_file_type", message: "File type is not allowed."}
		}
	}
	val.Data = slices.Clone(val.Data)
	return b.wrapExtra(reflect.ValueOf(val), operation), fieldProblem{}
}
