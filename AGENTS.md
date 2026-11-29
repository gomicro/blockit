# Agent Instructions

<Overview>
Blockit is a Go library for coordinating service readiness with asynchronous
dependencies. Callers can wait for individual blockers or combine them.
</Overview>

<TechStack>

- Use latest Go; see `go.mod` for the minimum and `.github/workflows/build.yml` for CI's version.
- The gRPC blocker uses `google.golang.org/grpc`; HTTP tests use Bogus.
- Lint with `golangci-lint` and `.golangci.yml`.

</TechStack>

<BuildValidate>

```sh
go fmt ./...
```

```sh
go vet ./...
```

```sh
go build ./...
```

```sh
go test ./...
```

```sh
go test -race ./...
```

```sh
golangci-lint run
```

</BuildValidate>

<RepositoryLayout>

- `blocker.go`, `multiblocker.go`: completion interface and combined blocker.
- `cbblocker/`: callback polling and merged context behavior.
- `channelblocker/`: readiness signaled by channel closure.
- `dbblocker/`: database ping blocker.
- `fileblocker/`: regular-file presence probes.
- `grpcblocker/`: gRPC health checks.
- `httpblocker/`: HTTP readiness probes.
- `tcpblocker/`: TCP reachability probes.
- `.github/workflows/`: CI configuration.

</RepositoryLayout>

<ArchitectureNotes>

- A blocker signals completion by closing its channel; cancellation also completes it.
- `MultiBlocker` snapshots children for each call; later additions affect future calls.
- Callback blockers merge constructor and call contexts; call-context values take precedence.
- Database tests use a fake SQL driver; they do not need a live database.

</ArchitectureNotes>

<KeyConventions>

- Preserve close-only completion channels; never send completion values.
- Keep cancellation responsive and require callbacks to honor their context.
- Require positive callback poll intervals and preserve wrapped errors.
- Do not copy a `MultiBlocker` after first use.
- Keep tests parallel-safe and exercise concurrent changes with the race detector.

</KeyConventions>

<Maintenance>
Keep this file accurate and useful as the repository evolves. When changes or
conversations establish confirmed, durable repository-wide facts or conventions,
update this file and remove stale guidance. Follow the agreed change scope and
approval workflow.
</Maintenance>
