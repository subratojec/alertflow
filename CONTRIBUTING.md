# Contributing to AlertFlow

## Local setup

Install Go 1.26 or newer (the version in [backend/go.mod](backend/go.mod)) and a Node version supported by the frontend's Vite lockfile: Node 20.19+ on the 20.x line, or Node 22.12+. For a fresh environment, use Node 24.

From the repository root:

```sh
(cd frontend && npm ci)
```

In one terminal, start the Go backend:

```sh
(cd backend && go run ./cmd/server)
```

In a second terminal, start Vite:

```sh
(cd frontend && npm run dev)
```

Open the local URL printed by Vite. It proxies `/api` to the backend on port 8080. The UI committed to `backend/cmd/server/ui/` is a placeholder; use Vite for day-to-day UI work.

## Tests and builds

```sh
(cd backend && go test ./...)
(cd frontend && npm run lint && npm run build)
(cd backend && go build ./cmd/alertflow)
```

To test the production-style embedded UI from source, use a disposable checkout:

```sh
(cd frontend && npm run build)
cp -R frontend/dist/. backend/cmd/server/ui/
(cd backend && go build -o ../alertflow-server ./cmd/server)
```

Do not include the generated frontend files or binaries in the diff. The repository's [Dockerfile](Dockerfile) performs this embed step in its build stages.

## Pull requests

Keep the change focused. Use a short imperative commit subject, link the relevant issue, and include the commands you ran and the result. For routing changes, include a small synthetic config and alert labels that exercise the behavior. Remove any credentials, internal hostnames, or real webhook URLs from examples and logs.

See the [CI integration guide](docs/ci-integration.md) to validate routing changes in a consumer repository.
