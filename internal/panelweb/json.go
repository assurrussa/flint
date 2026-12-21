package panelweb

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

func ReadJSON[T any](r *web.Request) (T, *web.Response) {
	return ReadJSONBody[T](r, r.Body)
}

func ReadJSONBody[T any](r *web.Request, inputBody io.Reader) (T, *web.Response) {
	var zero T
	const maxBody = 1 << 20
	body := &io.LimitedReader{R: inputBody, N: maxBody + 1}
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	var input *T
	var extra json.RawMessage
	err := decoder.Decode(&input)
	if err == nil && input != nil {
		err = decoder.Decode(&extra)
	}

	if body.N == 0 {
		return zero, CodedResponseError(r, http.StatusRequestEntityTooLarge, "request_too_large", "The panel request is too large.")
	}

	if !errors.Is(err, io.EOF) || input == nil {
		return zero, CodedResponseError(r, http.StatusBadRequest, "invalid_request", "Invalid panel request.")
	}

	return *input, nil
}

type MutationError struct {
	Choices      map[string][]resource.Choice `json:"choices,omitempty"`
	Message      string                       `json:"message"`
	Code         string                       `json:"code,omitempty"`
	Errors       map[string]string            `json:"errors,omitempty"`
	ErrorCodes   map[string]string            `json:"errorCodes,omitempty"`
	Record       *resource.Record             `json:"record,omitempty"`
	Notification *Notification                `json:"notification,omitempty"`
}

func ResponseError(r *web.Request, status int, message string) *web.Response {
	return CodedResponseError(r, status, "", message)
}

func CodedResponseError(r *web.Request, status int, code, message string) *web.Response {
	return web.JSON(MutationError{Message: message, Code: code, Notification: Notice(r, "error", message)}).WithStatus(status)
}
