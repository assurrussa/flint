# Flint Distributed Locks Adapter

`github.com/assurrussa/flint/integrations/locks` adds lease-based distributed
locks (`github.com/assurrussa/locker`) to a Laravel Go application via
`laravel.Options.Packages`.

## Installation

```sh
go get github.com/assurrussa/flint/integrations/locks@v0.1.0
```

## Registration & Usage

Install `locks.Package` in `laravel.Options.Packages`. Its zero value uses
Laravel's default Redis connection (or `FLINT_LOCKS_REDIS_CONNECTION`) and
automatically namespaces keys by application URL and environment (or
`FLINT_LOCKS_NAMESPACE`).

```go
package bootstrap

import (
	"context"
	"time"

	"github.com/assurrussa/locker"
	laravel "go.laravel.com"
	"github.com/assurrussa/flint/integrations/locks"
)

func appOptions() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			locks.Package{
				// RedisConnection: "locks", // Optional; defaults to FLINT_LOCKS_REDIS_CONNECTION or "default"
				// Namespace: "billing",     // Optional; defaults to FLINT_LOCKS_NAMESPACE or app URL+env
				Options: []locker.Option{locker.WithLeaseTTL(30 * time.Second)},
			},
		},
	}
}

func runCriticalJob(ctx context.Context) error {
	l := locks.From(ctx)
	lease, err := l.Acquire(ctx, "sync:invoices")
	if err != nil {
		return err
	}
	defer func() { _ = lease.Release(ctx) }()
	// Perform exclusive work while holding the lease.
	return nil
}
```

## Notes

- **Lazy Redis binding:** `Register` validates that the named Redis connection
  exists in `config.Redis.Connections` without opening a network connection at
  boot time.
- **Custom stores:** Pass a custom `locker.Store` in `Package.Store` (mutually
  exclusive with `RedisConnection`) for testing or non-Redis backends.
- **Zero core coupling:** This module has no dependency on `github.com/assurrussa/flint`
  and can be used in any Laravel Go application.
