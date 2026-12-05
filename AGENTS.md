# Flint

## Product boundary: extend the host Laravel application

- Flint adds an admin panel to an existing Laravel Go application. The acceptance scenario is an application that installs Flint while retaining its Laravel authentication, mailer, notification channels, queue configuration, and workers.
- Prefer Laravel's existing extension points. Ordinary notifications use the host's Laravel Mail, Notifications, and Queue APIs. Do not require a delivery gateway, private repository, or second queue to install Flint.
- NotifyHub is separately registered and opt-in. Starter examples may show how to configure it, but must not turn it on for public consumers. Custom Laravel notification channels (including Telegram) remain the host's choice.
- Independent Flint security mail is opt-in and retains its existing confidential, revocable outbox. Do not replace that path with ordinary notification queueing as part of a transport integration.

## Skills

- [upgrading-laravel-go](.agents/skills/upgrading-laravel-go/SKILL.md) covers updates to `go.laravel.com`. Follow the upgrade guide bundled with the target module version.
