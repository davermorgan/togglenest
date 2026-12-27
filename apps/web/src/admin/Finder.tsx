import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { useState, type ReactNode } from "react";
import { useSearchParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import { Loading } from "../app/RequireAuth";

/** The parts of an infinite query these components use. */
interface Pages<T> {
  data: { pages: { items: T[] }[] } | undefined;
  error: unknown;
  isPending: boolean;
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  fetchNextPage: () => unknown;
}

/** A list's next page, if there is one. */
export function More({ list }: { list: Pages<unknown> }) {
  if (!list.hasNextPage) return null;
  return (
    <Button
      label="More"
      outlined
      size="small"
      className="self-start"
      loading={list.isFetchingNextPage}
      onClick={() => void list.fetchNextPage()}
    />
  );
}

/** What was searched for. It's in the address, so going back finds it again. */
export function useSearch(): string {
  return useSearchParams()[0].get("search") ?? "";
}

/** A box to search by name or ID. */
export function SearchBox({ label }: { label: string }) {
  const search = useSearch();
  const [, setParams] = useSearchParams();
  const [text, setText] = useState(search);
  return (
    <form
      role="search"
      className="flex flex-wrap gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        setParams(text.trim() ? { search: text.trim() } : {});
      }}
    >
      <InputText aria-label={label} placeholder={label} value={text} onChange={(e) => setText(e.target.value)} maxLength={255} className="w-80 max-w-full" />
      <Button type="submit" label="Search" icon="pi pi-search" />
    </form>
  );
}

/** What was found, or why nothing is there. */
export function Found<T>({ list, what, row }: { list: Pages<T>; what: string; row: (item: T) => ReactNode }) {
  if (list.isPending) return <Loading label={`Loading ${what}`} />;
  if (list.error) return <ErrorMessage error={list.error} doing={`load the ${what}`} />;
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  if (items.length === 0) return <p className="text-ink-soft">No {what} found.</p>;
  return (
    <>
      <ul className="flex flex-col divide-y divide-line" aria-label={`Found ${what}`}>
        {items.map(row)}
      </ul>
      <More list={list} />
    </>
  );
}

export const day = (at: string) => new Date(at).toLocaleDateString("en-GB");
