package e2etest_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/queue"
	"go.laravel.com/sms"
	"go.laravel.com/smstest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

type nativeMailSink struct {
	subjects []string
}

func (s *nativeMailSink) Send(_ context.Context, email *mail.Email) error {
	s.subjects = append(s.subjects, email.Subject)

	return nil
}

type nativeTelegramText struct {
	Text string `json:"text"`
}

type nativeHostNotice struct{}

func (nativeHostNotice) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{
		Mail: mail.Message{Subject: "Host notice", Text: "Mail body"},
		Channels: []any{
			sms.Text{Body: "SMS body"},
			nativeTelegramText{Text: "Telegram body"},
		},
	}, nil
}

func TestFlintLeavesNativeCommunicationsToTheHost(t *testing.T) {
	t.Parallel()
	mailer := &nativeMailSink{}
	var telegram []string
	channel := notification.NewChannel("host-telegram",
		func(r notification.Routes) string {
			chat, _ := r["host-telegram"].(string)

			return chat
		},
		func(_ context.Context, chat string, msg nativeTelegramText) error {
			telegram = append(telegram, chat+": "+msg.Text)

			return nil
		})
	app := laraveltest.New(t, laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_URL":           "http://example.com",
			"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL":      "sqlite:" + filepath.Join(t.TempDir(), "consumer.sqlite"),
			"QUEUE_CONNECTION":  "database",
			"MAIL_MAILER":       "host",
			"MAIL_FROM_ADDRESS": "host@example.test",
		}),
		Packages: []laravel.Package{flint.New(flint.Config{
			ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
				return flint.Principal{Namespace: "host", Subject: "staff"}, true, nil
			},
			Authorize: func(context.Context, flint.Principal) error { return nil },
		})},
		Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{
			{Name: "0001_01_01_000002_create_jobs_table", Run: queue.CreateTables},
		},
		Mailers:              map[string]mail.Transport{"host": mailer},
		NotificationChannels: []notification.Channel{channel},
	})
	app.Command("migrate --force").AssertSuccessful()
	app.Get("/admin").AssertOK()
	texts := smstest.New(app)
	ctx := app.Context()
	address := mail.Addr("reader@example.test")
	if err := mail.To(address).Send(ctx, mail.Message{Subject: "Direct mail", Text: "Direct body"}); err != nil {
		t.Fatal(err)
	}
	routes := notification.Routes{"mail": address, "sms": "+15555550123", "host-telegram": "synthetic-chat"}
	if err := notification.OnQueue("host-notices").Queue(ctx, nativeHostNotice{}, routes); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mailer.subjects, []string{"Direct mail"}) || len(telegram) != 0 {
		t.Fatal("queued notification was delivered before the host worker")
	}
	texts.AssertSentTimes(0)
	app.Command("queue:work --stop-when-empty --queue host-notices").AssertSuccessful()
	if !slices.Equal(mailer.subjects, []string{"Direct mail", "Host notice"}) ||
		!slices.Equal(telegram, []string{"synthetic-chat: Telegram body"}) {
		t.Fatalf("unexpected host deliveries: mail=%v telegram=%v", mailer.subjects, telegram)
	}
	texts.AssertSentTimes(1)
	texts.AssertSent(func(m sms.Message) bool { return m.To == "+15555550123" && m.Text == "SMS body" })
}
