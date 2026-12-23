package inbox_test

import (
	"testing"

	"github.com/assurrussa/flint/inbox"
)

func TestModuleAndConstants(t *testing.T) {
	t.Parallel()
	if mod := inbox.Module(); mod.ID == "" {
		t.Fatal("expected non-empty inbox module ID")
	}
	if mod := inbox.Preferences(inbox.PreferencesConfig{}); mod.ID == "" {
		t.Fatal("expected non-empty preferences module ID")
	}
	if inbox.Inbox == "" || inbox.Default == inbox.Off || inbox.Mail == inbox.Telegram {
		t.Fatal("expected distinct inbox constants")
	}
}
