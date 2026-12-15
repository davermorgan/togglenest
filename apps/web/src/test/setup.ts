import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll } from "vitest";

// The first render of a test file loads PrimeReact and the router, which can
// take a few seconds, more under coverage.
configure({ asyncUtilTimeout: 10_000 });

// MSW answers the API in unit tests (ADR 0011). Tests add handlers with
// server.use(...), usually from FakeApi. Anything unhandled fails.
export const server = setupServer();

beforeAll(() => server.listen({ onUnhandledFrame: "error" }));
afterEach(() => {
  cleanup();
  server.resetHandlers();
  window.sessionStorage.clear();
});
afterAll(() => server.close());
