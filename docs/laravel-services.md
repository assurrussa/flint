# Laravel Go 0.4 services in Flint

## Invitation recovery

Run `flint:invitations:recover --isolated` to skip a second isolated run for the
same Flint table prefix. Use `--isolated=12` if automation needs a distinct
exit code for a skipped run. Laravel releases the lock on return and applies
its default one-hour expiry if the process dies.

For coordination across processes, use a shared lock store such as Redis or
the database cache with the same cache prefix. Memory locks are local to one
application instance. Plain invocations run independently. The scheduler
keeps its existing `WithoutOverlapping` guard. Invitation state and workflow
reconciliation still handle retries and late deliveries.
`TestInvitationRecoveryIsolation` exercises overlap and lock release.

## Resource queries and transactions

- A filtered `WithWhere` eager load keeps a parent visible when its related
  record is hidden. A host scope can explicitly require a matching record
  with `WithRequiredWhere`. `TestNativeRelationProjectionPreservesScopedPreload`
  covers both cases.
- In `TestResourceConnectionWrites`, the write hook captures a
  `db.TransactionObserver` from the business connection. The test reads its
  outcome after the request returns, including rollback on hook failure.
  Production callbacks that require a commit continue to use `db.AfterCommit`.

## Authentication and jobs

- Host login and logout already emit Laravel's typed authentication events.
  `TestIndependentAdminAndHostSessions` checks that independent administrator
  sign-in and sign-out leave those event counts unchanged.
- The administrator commands require an explicit email or a verified
  namespace and subject. A `console.Search` prompt would require an account
  directory that the host may never expose.
- Background operations can redispatch a job after an interrupted handoff.
  The database claim decides which worker can proceed. A queue uniqueness
  lock could suppress that recovery attempt, so these jobs keep their
  existing retry and claim logic.
