import { createBrowserRouter, createMemoryRouter, type RouteObject } from "react-router";
import { RequireAuth } from "./app/RequireAuth";
import { InviteCodes } from "./pages/InviteCodes";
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
      // Operators only: the page says so to anyone else.
      { path: "/invite-codes", element: <InviteCodes /> },
      { path: "*", element: <NotFound /> },
    ],
  },
];

export const createRouter = () => createBrowserRouter(routes);

/** For tests: the app's routes, starting at `path`. */
export const createTestRouter = (path: string) => createMemoryRouter(routes, { initialEntries: [path] });
