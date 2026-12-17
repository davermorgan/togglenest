import { Link } from "react-router";

export function NotFound() {
  return (
    <section className="flex flex-col items-start gap-4">
      <img src="/images/not-found.svg" alt="" width={320} height={160} />
      <h1 className="text-3xl">This page has flown</h1>
      <p className="text-ink-soft">There's nothing at this address. It may be wrong, or the page may have moved.</p>
      <Link to="/" className="text-link underline">
        Back to the start
      </Link>
    </section>
  );
}
