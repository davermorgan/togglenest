import { Message } from "primereact/message";
import { lazy, Suspense } from "react";
import { Navigate } from "react-router";
import { ApiError } from "../api/client";
import { ErrorMessage } from "../api/ErrorMessage";
import { useGetMe } from "../api/generated/identity";
import { Loading } from "./RequireAuth";

const Console = lazy(() => import("../admin/Console"));

// Lets operators into the admin console (ADR 0029), and downloads it only for
// them. This is for tidiness: the APIs check every request themselves.
export function OperatorOnly() {
  const me = useGetMe();
  if (me.isPending) return <Loading />;
  if (me.error) {
    // Not joined yet: "/" is where they do.
    if (me.error instanceof ApiError && me.error.code === "not_joined") return <Navigate to="/" replace />;
    return <ErrorMessage error={me.error} doing="load your account" />;
  }
  if (!me.data.operator) {
    return <Message severity="info" text="This is for the people who run this Togglenest." />;
  }
  return (
    <Suspense fallback={<Loading label="Opening the admin console" />}>
      <Console />
    </Suspense>
  );
}
