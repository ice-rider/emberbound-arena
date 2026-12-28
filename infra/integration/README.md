# Disposable integration environment

From the repository root, run `bash infra/integration/verify.sh` (Docker Engine, Compose v2 with `--wait`, Bash and curl). No production configuration, credentials or fixed ports are needed. Do not supply an existing database; the script always creates its own Compose project.

Each of **three sequential cold starts** runs the actual API plus version- and digest-pinned PostgreSQL and Redis. Liveness does not depend on storage. Readiness is 503 before the migration and 200 after it. Running the migration twice must preserve the original migration timestamps and the two version rows.

Case A creates and reads a sentinel in its own PostgreSQL database and writes it to Redis. Case B gets a different database and resets only Redis DB 1 inside the disposable container. The same fixture table in B must be empty while the row in A must still exist. Residue is deliberately left at the end of each run, so the next start tests teardown itself. PostgreSQL and Redis have no published ports and their data lives on tmpfs; only HTTP is exposed, on a dynamically assigned loopback port.

The `Storage integration` workflow executes on every pull request on **GitHub-hosted Ubuntu**, including docs-only changes. Its summary and logs show one result per cold start. A failing assertion, failed readiness probe or failed cleanup fails the job.
