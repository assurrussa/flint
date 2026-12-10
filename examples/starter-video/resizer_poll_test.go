package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gologger "github.com/assurrussa/gologger"
	clientresizer "github.com/assurrussa/gouploads/domain/files/service/client_resizer"
	"github.com/assurrussa/outbox/outbox"
	outboxtypes "github.com/assurrussa/outbox/shared/types"
)

func TestResizeContinuationDoesNotHoldUploadWorker(t *testing.T) {
	const identity = "flint-test"
	for _, tt := range []struct {
		name, status, identity   string
		expired, deferJob, error bool
		failed, saved            int
	}{
		{name: "running defers", status: "running", identity: identity, deferJob: true},
		{name: "completion saves", status: "done", identity: identity, saved: 1},
		{name: "failed keeps original", status: "failed", identity: identity, failed: 1},
		{name: "timeout keeps original", expired: true, failed: 1},
		{name: "rejects other job", status: "done", identity: "not-current", error: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			job := outboxtypes.NewJobID()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.expired || r.Method != http.MethodGet || r.URL.Path != "/jobs/"+job.String() {
					t.Error("continuation must only poll the known, unexpired job")
				}
				if err := json.NewEncoder(w).Encode(clientresizer.JobResponse{
					JobID: job, IdempotencyKey: tt.identity, Status: tt.status,
					Artifacts: []clientresizer.JobArtifact{{Preset: "output", URL: "http://" + r.Host + "/fixture"}},
				}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			client, err := clientresizer.New(clientresizer.NewOptions(server.Client(), server.URL+"/jobs", server.URL+"/jobs", gologger.Discard()))
			if err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(time.Minute)
			if tt.expired {
				deadline = time.Now().Add(-time.Minute)
			}
			ticket := resizePollTicket{resizeTicket: resizeTicket{
				FileID: 10, Job: job, IdempotencyKey: identity, MediaType: "video", Profile: "output",
			}, Deadline: deadline}
			body, err := json.Marshal(ticket)
			if err != nil {
				t.Fatal(err)
			}
			var saved, failed int
			handler := resizePoll{
				client: client,
				save:   func(context.Context, resizeTicket, clientresizer.JobArtifact) error { saved++; return nil },
				failed: func(context.Context, resizeTicket) error { failed++; return nil },
			}
			err = handler.Handle(t.Context(), string(body))
			_, deferred := outbox.DeferTime(err)
			if (err != nil) != (tt.error || tt.deferJob) || deferred != tt.deferJob || saved != tt.saved || failed != tt.failed {
				t.Fatalf("got error %v, defer %v, saved %d, failed %d", err, deferred, saved, failed)
			}
		})
	}
}
