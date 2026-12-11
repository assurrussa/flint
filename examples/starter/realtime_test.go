package main

import (
	"testing"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
)

func TestUploadRealtimeUsesCanonicalActorChannel(t *testing.T) {
	owner := flint.Principal{Namespace: "flint-admin", Subject: "1"}
	mapped, err := uploadActor(owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	channel := "private-" + uploadLivePrefix + mapped.UserUUID.String()
	access, err := uploadChannelAccess(t.Context(), channel)
	if err != nil || !access.CheckEvent || !access.MatchPrincipal(owner) {
		t.Fatalf("actor channel %q rejected: %v", channel, err)
	}
	for _, other := range []flint.Principal{
		{Namespace: "flint-admin", Subject: "2"},
		{Namespace: "flint-admin", Subject: "01"},
		{Namespace: "laravel", Subject: "1"},
	} {
		if access.MatchPrincipal(other) {
			t.Fatalf("channel accepted a different/noncanonical actor %#v", other)
		}
	}
	if _, err := uploadChannelAccess(t.Context(), uploadLivePrefix+mapped.UserUUID.String()); err == nil {
		t.Fatal("public channel accepted")
	}
}

func TestUploadRealtimeOptInIsSeparateFromCategoryMode(t *testing.T) {
	for _, tc := range []struct {
		name     string
		realtime map[string]string
		live     bool
		refuse   bool
	}{
		{name: "default"},
		{name: "enabled", realtime: map[string]string{"FLINT_UPLOAD_REALTIME": "true"}, live: true},
		{name: "exclusive", realtime: map[string]string{"FLINT_UPLOAD_REALTIME": "true", "FLINT_REALTIME": "true"}, refuse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			video, err := optionalVideo(config.NewEnv(tc.realtime))
			if tc.refuse {
				if err == nil {
					t.Fatal("enabled two gateways")
				}
			} else if err != nil || video == nil || (video.live != nil) != tc.live {
				t.Fatalf("unexpected upload realtime setting: %v", err)
			}
		})
	}
}
