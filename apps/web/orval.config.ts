import { defineConfig } from "orval";

// Generates the API clients from the specs (ADR 0002, ADR 0008): TanStack
// Query hooks and types, in src/api/generated. Never edit those files:
// change the spec and run `pnpm generate:api`.
const service = (name: string, infinite: string[] = []) => ({
  input: `../../api/${name}/openapi.yaml`,
  output: {
    target: `src/api/generated/${name}.ts`,
    client: "react-query" as const,
    // The request shape our mutator takes: no axios is used.
    httpClient: "axios" as const,
    baseUrl: `/api/${name}`,
    // Not cleaned: both clients share the folder, and each run rewrites its file.
    clean: false,
    override: {
      // Our own fetch wrapper: adds the access token, throws ApiError.
      mutator: { path: "src/api/client.ts", name: "apiFetch" },
      operations: Object.fromEntries(
        infinite.map((op) => [op, { query: { useInfinite: true, useInfiniteQueryParam: "cursor" } }]),
      ),
    },
  },
});

export default defineConfig({
  identity: service("identity", ["listInviteCodes", "listOperatorActions", "findAccounts", "findOrganisations"]),
  flags: service("flags", ["listAnyProjects", "listAnyFlags", "listOperatorActions"]),
});
