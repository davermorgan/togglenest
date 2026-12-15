import { QueryClientProvider } from "@tanstack/react-query";
import { PrimeReactProvider } from "primereact/api";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { AuthProvider } from "react-oidc-context";
import { RouterProvider } from "react-router";
import { createQueryClient } from "./api/queryClient";
import { authConfig } from "./auth/config";
import { createRouter } from "./routes";
import "./index.css";

const root = document.getElementById("root");
if (!root) throw new Error("Missing #root element");

createRoot(root).render(
  <StrictMode>
    <PrimeReactProvider>
      <AuthProvider {...authConfig}>
        <QueryClientProvider client={createQueryClient()}>
          <RouterProvider router={createRouter()} />
        </QueryClientProvider>
      </AuthProvider>
    </PrimeReactProvider>
  </StrictMode>,
);
