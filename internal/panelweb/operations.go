package panelweb

import (
	"context"

	"go.laravel.com/web"
)

type operationsKey struct{}

// WithOperations allows the resource list to advertise registered queue endpoints.
func WithOperations(r *web.Request) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), operationsKey{}, true))
}

func OperationsEnabled(r *web.Request) bool {
	ok, _ := r.Context().Value(operationsKey{}).(bool)
	return ok
}

const OperationCenterProp = "operationCenter"
