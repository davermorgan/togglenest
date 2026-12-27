import { Link, useSearchParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import { useCountEvaluations, type EvaluationCount } from "../api/generated/flags";
import { useGetAnyOrganisation } from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";
import { day } from "./Finder";

const views = { organisation: "Organisations", project: "Projects" } as const;
const periods = { 7: "7 days", 30: "30 days" } as const;
type By = keyof typeof views;

// Whose apps ask for flags most (ADR 0031): to plan for, and to spot misuse.
export function Usage() {
  const [params, setParams] = useSearchParams();
  const by: By = params.get("by") === "project" ? "project" : "organisation";
  const days = params.get("days") === "30" ? 30 : 7;
  const counts = useCountEvaluations({ by, days }, { query: { staleTime: 0 } });
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">Usage</h1>
      <p className="max-w-prose text-ink-soft">
        How often apps ask for flags. An app asking for all its flags at once counts as one request, even when the answer
        is that nothing has changed. Those refused for coming too fast are counted apart. Days are in UTC, and today's is so far.
      </p>
      <div className="flex flex-wrap gap-x-8 gap-y-2">
        <Choice label="Count by" options={views} chosen={by} onChange={(v) => setParams({ by: v, days: String(days) })} />
        <Choice label="Over" options={periods} chosen={days} onChange={(v) => setParams({ by, days: v })} />
      </div>
      {counts.isPending ? (
        <Loading label="Counting" />
      ) : counts.error ? (
        <ErrorMessage error={counts.error} doing="count requests" />
      ) : counts.data.items.length === 0 ? (
        <p className="text-ink-soft">No app has asked for flags in that time.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <caption className="pb-2 text-left text-ink-soft">
              The most requests first, {day(counts.data.from)} to {day(counts.data.to)}. Each trend has its own scale.
            </caption>
            <thead>
              <tr className="border-b border-line">
                <th className="py-2 pr-4">{by === "project" ? "Project" : "Organisation"}</th>
                <th className="py-2 pr-4 text-right">Requests</th>
                <th className="py-2 pr-4 text-right">{days} days before</th>
                <th className="py-2 pr-4 text-right">Nothing changed</th>
                <th className="py-2 pr-4 text-right">Too fast</th>
                <th className="py-2">Trend</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line tabular-nums">
              {counts.data.items.map((c) => (
                <Row key={c.project?.id ?? c.organisationId} count={c} from={counts.data.from} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function Choice<K extends string | number>(props: {
  label: string;
  options: { [k in K]: string };
  chosen: K;
  onChange: (value: string) => void;
}) {
  return (
    <label className="flex items-center gap-2 text-sm">
      {props.label}
      <select
        className="rounded-md border border-line bg-white p-2"
        value={props.chosen}
        onChange={(e) => props.onChange(e.target.value)}
      >
        {Object.entries<string>(props.options).map(([value, label]) => (
          <option key={value} value={value}>
            {label}
          </option>
        ))}
      </select>
    </label>
  );
}

const number = (n: number) => n.toLocaleString("en-GB");

function Row({ count: c, from }: { count: EvaluationCount; from: string }) {
  // Names of organisations are identity's; there are at most 20, and they're cached.
  const organisation = useGetAnyOrganisation(c.organisationId);
  const name = organisation.data?.name ?? c.organisationId;
  return (
    <tr>
      <td className="py-2 pr-4">
        {c.project && <span className="block font-medium">{c.project.name}</span>}
        <Link to={`/admin/organisations/${c.organisationId}`} className="text-link underline">
          {name}
        </Link>
      </td>
      <td className="py-2 pr-4 text-right font-semibold">{number(c.requests)}</td>
      <td className="py-2 pr-4 text-right">{number(c.previous)}</td>
      <td className="py-2 pr-4 text-right">{number(c.unchanged)}</td>
      <td className="py-2 pr-4 text-right">{number(c.refused)}</td>
      <td className="py-2">
        <Trend days={c.days} from={from} />
      </td>
    </tr>
  );
}

const height = 32;
const width = 180;

/** Requests on each day, as bars. The day and number show on hover. */
function Trend({ days, from }: { days: number[]; from: string }) {
  const most = Math.max(...days, 1);
  const step = width / days.length;
  return (
    <svg
      role="img"
      aria-label={`Requests each day: ${days.map(number).join(", ")}`}
      width={width}
      height={height}
      className="fill-link"
    >
      <line x1="0" x2={width} y1={height - 0.5} y2={height - 0.5} className="stroke-line" />
      {days.map((n, i) => {
        // Any requests at all are visible.
        const h = n === 0 ? 0 : Math.max((n / most) * (height - 2), 2);
        const date = new Date(`${from}T00:00:00Z`);
        date.setUTCDate(date.getUTCDate() + i);
        return (
          <g key={i} className="hover:fill-ink">
            {/* The whole column can be hovered, not only its bar. */}
            <rect x={i * step} y="0" width={step} height={height} fill="transparent" />
            <rect x={i * step + 1} y={height - 1 - h} width={step - 2} height={h} rx={h > 4 ? 1.5 : 0} />
            <title>{`${date.toLocaleDateString("en-GB", { timeZone: "UTC" })}: ${number(n)}`}</title>
          </g>
        );
      })}
    </svg>
  );
}
