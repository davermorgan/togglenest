import { Button } from "primereact/button";
import { ErrorMessage } from "../api/ErrorMessage";
import { useListOperatorActionsInfinite } from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";

const did: { [action: string]: string } = {
  invite_code_created: "Made an invite code",
};

// What operators have done (ADR 0029). Nothing here can be changed.
export function Record() {
  const actions = useListOperatorActionsInfinite(
    { limit: 50 },
    // Things done in other sections since should show.
    { query: { staleTime: 0, getNextPageParam: (last) => last.nextCursor ?? undefined } },
  );
  const items = actions.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <section className="flex flex-col gap-6">
      <h1 className="text-3xl">Record</h1>
      <p className="text-sm text-ink-soft">What operators have done, newest first. Each is kept for a year.</p>
      {actions.isPending ? (
        <Loading label="Loading the record" />
      ) : actions.error ? (
        <ErrorMessage error={actions.error} doing="load the record" />
      ) : items.length === 0 ? (
        <p>Nothing yet.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-line">
                {["When", "Who", "What", "To", "Why"].map((h) => (
                  <th key={h} className="py-2 pr-4 font-medium">
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {items.map((a) => (
                <tr key={a.id} className="border-b border-line">
                  <td className="whitespace-nowrap py-2 pr-4">
                    <time dateTime={a.at}>
                      {new Date(a.at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}
                    </time>
                  </td>
                  <td className="py-2 pr-4">{a.operator.displayName ?? a.operator.id}</td>
                  <td className="py-2 pr-4">{did[a.action] ?? a.action}</td>
                  <td className="whitespace-nowrap py-2 pr-4 font-mono">{a.target.id}</td>
                  <td className="py-2 pr-4">{a.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {actions.hasNextPage && (
        <Button
          label="More"
          outlined
          size="small"
          className="self-start"
          loading={actions.isFetchingNextPage}
          onClick={() => void actions.fetchNextPage()}
        />
      )}
    </section>
  );
}
