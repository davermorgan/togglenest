import { QueryClient } from "@tanstack/react-query";
import { ApiError } from "./client";

// Server data lives here and nowhere else (ADR 0008).
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        // Retrying a 4xx won't change the answer; network and 5xx errors may pass.
        retry: (failures, error) => !(error instanceof ApiError && error.status < 500) && failures < 2,
        staleTime: 30_000,
        refetchOnWindowFocus: false,
      },
    },
  });
}
