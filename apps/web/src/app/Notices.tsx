import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import type { ReactNode } from "react";
import {
  getListNoticesQueryKey,
  useDismissNotice,
  useListNotices,
  type NoticeLevel,
  type NoticeList,
} from "../api/generated/identity";

// Text with Markdown links, and nothing else of Markdown (ADR 0033). Only
// https ones become links: anything else stays as it was typed.
const link = /\[([^\]]+)\]\((https:\/\/[^\s)]+)\)/g;

export function NoticeText({ message }: { message: string }) {
  const parts: ReactNode[] = [];
  let from = 0;
  for (const m of message.matchAll(link)) {
    parts.push(
      message.slice(from, m.index),
      <a key={m.index} href={m[2]} target="_blank" rel="noopener noreferrer" className="font-semibold underline">
        {m[1]}
      </a>,
    );
    from = m.index + m[0].length;
  }
  return (
    <>
      {parts}
      {message.slice(from)}
    </>
  );
}

/** A notice as people see it. */
export function NoticeBanner(props: { message: string; level: NoticeLevel; children?: ReactNode }) {
  const warning = props.level === "warning";
  return (
    <div
      role={warning ? "alert" : "status"}
      className={`flex items-center gap-3 rounded-lg border-l-4 p-3 text-ink ${warning ? "border-beak bg-chick/40" : "border-link bg-sky-pale"}`}
    >
      <i aria-hidden className={`pi ${warning ? "pi-exclamation-triangle" : "pi-info-circle"}`} />
      <p className="flex-1 whitespace-pre-line break-words">
        {warning && <strong>Warning: </strong>}
        <NoticeText message={props.message} />
      </p>
      {props.children}
    </div>
  );
}

/** What the people who run this Togglenest want whoever's signed in to know. */
export function Notices() {
  const queryClient = useQueryClient();
  // Not worth an error of its own if it fails: the page is what they came for.
  const notices = useListNotices({ query: { refetchInterval: 5 * 60 * 1000 } });
  const key = getListNoticesQueryKey();
  const dismiss = useDismissNotice({
    mutation: {
      // Gone at once. If that fails, it's back when they're next fetched.
      onMutate: ({ noticeId }) =>
        queryClient.setQueryData<NoticeList>(key, (l) => l && { items: l.items.filter((n) => n.id !== noticeId) }),
      onError: () => void queryClient.invalidateQueries({ queryKey: key }),
    },
  });
  if (!notices.data?.items.length) return null;
  return (
    <section aria-label="Notices" className="mb-6 flex flex-col gap-2">
      {notices.data.items.map((n) => (
        <NoticeBanner key={n.id} message={n.message} level={n.level}>
          <Button label="Dismiss" size="small" text onClick={() => dismiss.mutate({ noticeId: n.id })} />
        </NoticeBanner>
      ))}
    </section>
  );
}
