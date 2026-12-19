# 0024. Prod's database is backed up daily; dev's isn't

- Status: Proposed
- Date: 2026-12-19

## Context

Each environment's database is a free M0 cluster in MongoDB Atlas (ADR 0009). It holds everything people make: accounts, organisations, projects, flags and SDK keys. M0 has no backups unless Atlas's paid add-on is turned on, so a bad migration, a bug that deletes data, or a mistake in the Atlas console would lose it all. Prod hasn't been deployed yet, so it has no data to move.

Atlas offers, as of December 2026:

- **M0 with daily backups**: $0.10 a day, at most $3 a month. Keeps the last four daily snapshots. In private preview, so it may not be offered; turned on in the Atlas UI, and nothing says Terraform can manage it.
- **Flex**: $8 a month at up to 100 operations a second, capped at $30. Daily snapshots, the last eight kept, always on. 5 GB of storage and 500 connections. Supports AWS IAM sign-in, which the services use (ADR 0009). Terraform's `mongodbatlas_advanced_cluster` can make it.
- **Dedicated clusters (M10 and up)**: continuous backup and point-in-time restore, from roughly $60 a month. More than a beta needs.
- **Our own dumps**: a scheduled job that copies each database to S3. Free on M0, but it's code to write, run and test restores for.

## Decision

- **Prod's cluster is Flex from its first release.** Daily snapshots, eight days kept, managed by Atlas, for $8 a month. Starting there means no move between cluster types later, which Atlas and Terraform may not do in place; `prevent_destroy` stops Terraform from replacing a cluster that holds data.
- **Dev stays on a free M0 with no backups.** Its data is test data; if it's lost, sign in again.
- **Termination protection is on** for prod's cluster, as well as `prevent_destroy`, so it can't be deleted from the Atlas console by mistake either. Deleting a cluster deletes its snapshots.
- **A restore is tried before open sign-up**: restore a snapshot of prod to a new cluster, and check the services can read it. A backup that's never been restored isn't known to work.
- **Revisit** when prod nears Flex's limits (5 GB, 500 connections, or the $30 cap), or when a day's lost changes is too much to lose: then a dedicated cluster, with point-in-time restore.

## Consequences

- Prod costs $8 a month or more from its first release, on Atlas's bill, not AWS's budget (ADR 0023).
- Up to a day of changes can be lost: snapshots are daily, with no point-in-time restore.
- A self-hoster chooses per environment: the module takes the cluster's tier.
