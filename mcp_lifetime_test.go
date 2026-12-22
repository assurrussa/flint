package flint_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/flint"
)

func TestMCPGrantLifetime(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(fmt.Sprintf("remote=%t", remote), func(t *testing.T) {
			var cfg *flint.MCPRemoteConfig
			if remote {
				cfg = remoteConfig()
			}
			f, _ := setupMCPTransports(t, "", nil, cfg)
			path, body := mcpPath, `{"name":"client","resources":["reports"],"current":"`+mcpPassword+`"}`
			if remote {
				f.permissions(t, flint.MCPUse, flint.MCPRemote, "reports.related")
				path, body = remotePath, f.remoteForm(t)
			}
			issue := func(days int) string {
				return strings.Replace(body, "{", fmt.Sprintf(`{"days":%d,`, days), 1)
			}
			for _, days := range []int{1, 7, 30, 90, 46} {
				res := f.post(t, f.cookie, path, issue(days)).AssertOK()
				type dates struct {
					CreatedAt time.Time `json:"createdAt"`
					ExpiresAt time.Time `json:"expiresAt"`
				}
				var receipt struct {
					Key   dates `json:"key"`
					Grant dates `json:"grant"`
				}
				if err := json.Unmarshal([]byte(res.Body), &receipt); err != nil {
					t.Fatal(err)
				}
				row := receipt.Key
				if remote {
					row = receipt.Grant
				}
				if row.ExpiresAt.Sub(row.CreatedAt) != time.Duration(days)*24*time.Hour {
					t.Fatalf("wrong expiry for %d days", days)
				}
			}
			for _, days := range []int{-1, 0, 91} {
				f.post(t, f.cookie, path, issue(days)).AssertStatus(http.StatusUnprocessableEntity)
			}
		})
	}
}
