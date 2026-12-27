import type { ReactNode } from "react";
import { ErrorMessage } from "../api/ErrorMessage";
import { useGetFlagsDeployment, type Limits } from "../api/generated/flags";
import { useGetDeployment, type Service } from "../api/generated/identity";
import { oidcAuthority } from "../auth/config";

// What's running, whether it's well, how it's set up, and the way to the
// tools that watch it (ADR 0034). All from configuration.
export function Deployment() {
  // Health is now's, not what it was when the page was last open.
  const fresh = { query: { staleTime: 0, retry: false } };
  const identity = useGetDeployment(fresh);
  const flags = useGetFlagsDeployment(fresh);
  const d = identity.data;
  const cell = "border-b border-line px-2 py-1 text-left";
  return (
    <section aria-labelledby="deployment" className="flex flex-col gap-4">
      <h2 id="deployment" className="text-xl">
        About this deployment
      </h2>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr>
              {["Service", "Health", "Version", "Telemetry"].map((h) => (
                <th key={h} scope="col" className={cell}>
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {[
              { name: "identity", query: identity },
              { name: "flags", query: flags },
            ].map(({ name, query }) => (
              <tr key={name}>
                <th scope="row" className={`${cell} font-mono font-normal`}>
                  {name}
                </th>
                <td className={cell}>
                  <Health pending={query.isPending} service={query.error ? undefined : query.data?.service} />
                </td>
                <td className={cell}>{query.data && <Version service={query.data.service} />}</td>
                <td className={cell}>{query.data && (query.data.service.telemetry ? "Sent" : "Not sent")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {identity.error && <ErrorMessage error={identity.error} doing="load the settings" />}
      {d && (
        <dl className="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[max-content_1fr]">
          {d.environment && <Setting name="Environment">{d.environment}</Setting>}
          <Setting name="Joining">{d.signUp === "invite" ? "Takes an invite code" : "Open to anyone"}</Setting>
          <Setting name="People in an organisation">Up to {d.maxMembers}</Setting>
          {flags.data && <Setting name="Limits">{describe(flags.data.limits)}</Setting>}
          <Setting name="Signs in with">
            <code className="break-all">{oidcAuthority}</code>
          </Setting>
          {d.sdkUrl && (
            <Setting name="Apps ask for flags at">
              <code className="break-all">{d.sdkUrl}</code>
            </Setting>
          )}
        </dl>
      )}
      {d && d.links.length > 0 && (
        <nav aria-label="Tools that watch it">
          <ul className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
            {d.links.map((l) => (
              <li key={`${l.name} ${l.url}`}>
                <a href={l.url} target="_blank" rel="noopener noreferrer" className="text-link underline">
                  {l.name} <i aria-hidden className="pi pi-external-link text-xs" />
                  <span className="sr-only">(opens in a new tab)</span>
                </a>
              </li>
            ))}
          </ul>
        </nav>
      )}
      <p className="text-sm text-ink-soft">All of this is set in the deployment&apos;s configuration.</p>
    </section>
  );
}

function Setting({ name, children }: { name: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-ink-soft">{name}</dt>
      <dd>{children}</dd>
    </>
  );
}

function Health({ pending, service }: { pending: boolean; service: Service | undefined }) {
  if (pending) return <span className="text-ink-soft">Checking</span>;
  const [icon, text] = !service
    ? ["pi-times-circle", "Not answering"]
    : service.databaseReachable
      ? ["pi-check-circle", "Well"]
      : ["pi-exclamation-triangle", "Can't reach its database"];
  return (
    <span className={text === "Well" ? undefined : "font-semibold"}>
      <i aria-hidden className={`pi ${icon} text-xs`} /> {text}
    </span>
  );
}

function Version({ service }: { service: Service }) {
  return (
    <>
      {service.version} {service.commit && <code title={service.commit}>({service.commit.slice(0, 7)})</code>}
    </>
  );
}

function describe(l: Limits): string {
  const parts = [
    l.projects && `${l.projects} projects`,
    l.flags && `${l.flags} flags a project`,
    l.sdkKeys && `${l.sdkKeys} SDK keys a project`,
    l.requestsPerSecond && `${l.requestsPerSecond} requests a second for each key`,
  ].filter(Boolean);
  return parts.length ? parts.join(", ") : "None";
}
