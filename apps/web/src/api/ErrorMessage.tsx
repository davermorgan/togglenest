import { Button } from "primereact/button";
import { Message } from "primereact/message";
import { useAuth } from "react-oidc-context";
import { Link } from "react-router";
import { ApiError } from "./client";

type Props = {
  error: unknown;
  /** What was being done, e.g. "load your flags". */
  doing: string;
};

/** Says what went wrong in words, and offers the way out where there is one. */
export function ErrorMessage({ error, doing }: Props) {
  const auth = useAuth();
  const status = error instanceof ApiError ? error.status : undefined;

  if (status === 401) {
    return (
      <div role="alert" className="flex flex-col items-start gap-3">
        <Message severity="warn" text="You've been signed out. Sign in again to carry on." />
        <Button label="Sign in" icon="pi pi-sign-in" size="small" onClick={() => void auth.signinRedirect()} />
      </div>
    );
  }
  if (status === 404) {
    return (
      <div role="alert" className="flex flex-col items-start gap-3">
        <Message severity="info" text="There's nothing here, or it isn't yours to see." />
        <Link to="/" className="text-teal-700 underline">
          Back to the start
        </Link>
      </div>
    );
  }
  const detail = error instanceof Error ? error.message : String(error);
  return <Message role="alert" severity="error" text={`Couldn't ${doing}: ${detail}`} />;
}
