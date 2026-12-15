import { Link } from "react-router";

export function NotFound() {
  return (
    <section className="flex flex-col items-start gap-3">
      <h1 className="text-2xl font-semibold">There's nothing here</h1>
      <Link to="/" className="text-teal-700 underline">
        Back to the start
      </Link>
    </section>
  );
}
