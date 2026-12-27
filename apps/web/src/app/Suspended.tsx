import { Message } from "primereact/message";
import { useGetMe, type Suspended as Suspension } from "../api/generated/identity";

const ends = (s: Suspension) =>
  s.until
    ? ` It ends on ${new Date(s.until).toLocaleString("en-GB", { dateStyle: "long", timeStyle: "short" })}.`
    : " If you think that's a mistake, get in touch with the people who run this Togglenest.";

// What someone whose account is suspended gets instead of every page (ADR
// 0030). The APIs refuse them too.
export function SuspendedAccount({ suspended }: { suspended: Suspension }) {
  return (
    <section className="flex flex-col gap-3">
      <h1 className="text-3xl">Your account is suspended</h1>
      {suspended.reason ? (
        <>
          <p>An operator suspended it.{ends(suspended)}</p>
          <p>Their reason: {suspended.reason}</p>
        </>
      ) : (
        <p>It's being removed.</p>
      )}
    </section>
  );
}

/** Says so, if the organisation is suspended: it can be seen but not changed. */
export function SuspendedOrganisation({ organisationId }: { organisationId: string }) {
  const me = useGetMe();
  const suspended = me.data?.organisations.find((o) => o.id === organisationId)?.suspended;
  if (!suspended) return null;
  return (
    <Message
      severity="warn"
      className="justify-start"
      text={
        suspended.reason
          ? `This organisation is suspended, so nothing in it can be changed. Apps keep getting its flags as they are.${ends(suspended)} The reason given: ${suspended.reason}`
          : "This organisation is being removed, so nothing in it can be changed."
      }
    />
  );
}
