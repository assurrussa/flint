package crud

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/resource"
)

type multipartChoiceFixture struct {
	resource.FileProcessor
	automatic bool
}

func (p multipartChoiceFixture) Automatic() bool { return p.automatic }

func TestMultipartProcessingChoiceRequiresAnActualManualUpload(t *testing.T) {
	h := resourceHandler{}
	settings := map[string]*resource.Upload{
		"photo":  {Processing: multipartChoiceFixture{}},
		"auto":   {Processing: multipartChoiceFixture{automatic: true}},
		"absent": {Processing: multipartChoiceFixture{}},
		"plain":  {},
	}
	files := map[string][]*web.Upload{
		"photo": {{}},
		"auto":  {{}},
		"plain": {{}},
	}
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{raw: `["photo"]`, want: http.StatusOK},
		{raw: `["photo","photo"]`, want: http.StatusUnprocessableEntity},
		{raw: `["absent"]`, want: http.StatusUnprocessableEntity},
		{raw: `["auto"]`, want: http.StatusUnprocessableEntity},
		{raw: `["plain"]`, want: http.StatusUnprocessableEntity},
		{raw: `{"photo":true}`, want: http.StatusBadRequest},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			r := &web.Request{Request: httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/admin/images", nil)}
			choices, rejected := h.multipartProcessingChoices(r, tc.raw, settings, files)
			if tc.want == http.StatusOK {
				if rejected != nil || len(choices) != 1 || !choices["photo"] {
					t.Fatalf("validated choices = %v, rejected = %v", choices, rejected)
				}
			} else if rejected == nil || rejected.Status != tc.want || len(choices) != 0 {
				t.Fatalf("unexpected processing response %v, choices %v, want HTTP %d", rejected, choices, tc.want)
			}
		})
	}
}
