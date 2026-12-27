import { createBrowserRouter, createMemoryRouter, Navigate, type RouteObject } from "react-router";
import { OperatorOnly } from "./app/OperatorOnly";
import { RequireAuth } from "./app/RequireAuth";
import { JoinTeam } from "./pages/JoinTeam";
import { NotFound } from "./pages/NotFound";
import { Organisation } from "./pages/Organisation";
import { People } from "./pages/People";
import { ProjectPage } from "./pages/ProjectPage";
import { Start } from "./pages/Start";

export const routes: RouteObject[] = [
  // Signed out: what Togglenest is. Signed in: join, or your organisation.
  { path: "/", element: <Start /> },
  {
    element: <RequireAuth />,
    children: [
      { path: "/organisations/:organisationId", element: <Organisation /> },
      { path: "/organisations/:organisationId/people", element: <People /> },
      { path: "/join-team", element: <JoinTeam /> },
      { path: "/projects/:projectId", element: <ProjectPage /> },
      // The admin console, for operators only (ADR 0029).
      { path: "/admin/*", element: <OperatorOnly /> },
      // Where invite codes were before it.
      { path: "/invite-codes", element: <Navigate to="/admin/invite-codes" replace /> },
      { path: "*", element: <NotFound /> },
    ],
  },
];

export const createRouter = () => createBrowserRouter(routes);

/** For tests: the app's routes, starting at `path`. */
export const createTestRouter = (path: string) => createMemoryRouter(routes, { initialEntries: [path] });
