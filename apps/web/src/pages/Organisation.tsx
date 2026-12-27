import { useQueryClient } from "@tanstack/react-query";
import { Button } from "primereact/button";
import { InputText } from "primereact/inputtext";
import { useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import { getListProjectsQueryKey, useCreateProject, useListProjects } from "../api/generated/flags";
import { useGetMe } from "../api/generated/identity";
import { Loading } from "../app/RequireAuth";
import { SuspendedOrganisation } from "../app/Suspended";

// An organisation's projects, and making a new one.
export function Organisation() {
  const { organisationId = "" } = useParams();
  const me = useGetMe();
  const projects = useListProjects({ organisationId, limit: 100 });
  const org = me.data?.organisations.find((o) => o.id === organisationId);

  return (
    <section className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-3xl">{org?.name ?? "Projects"}</h1>
        <Link to={`/organisations/${organisationId}/people`} className="text-link underline">
          People
        </Link>
      </div>
      <SuspendedOrganisation organisationId={organisationId} />
      {projects.isPending ? (
        <Loading label="Loading projects" />
      ) : projects.error ? (
        <ErrorMessage error={projects.error} doing="load the projects" />
      ) : projects.data.items.length === 0 ? (
        <p className="text-ink-soft">The nest is empty. Make a project to hold the flags for one app or product.</p>
      ) : (
        <ul className="grid gap-3 sm:grid-cols-2">
          {projects.data.items.map((p) => (
            <li key={p.id}>
              <Link
                to={`/projects/${p.id}`}
                className="block rounded-2xl border-2 border-line bg-white p-5 transition-colors hover:border-ink hover:bg-sky-pale"
              >
                <span className="font-display text-lg font-extrabold">{p.name}</span>
                <span className="block text-sm text-ink-soft">
                  {p.environments.map((e) => e.name).join(" · ")}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
      <NewProject organisationId={organisationId} />
    </section>
  );
}

function NewProject({ organisationId }: { organisationId: string }) {
  const [name, setName] = useState("");
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const create = useCreateProject({
    mutation: {
      onSuccess: (p) => {
        void queryClient.invalidateQueries({ queryKey: getListProjectsQueryKey({ organisationId }) });
        void navigate(`/projects/${p.id}`);
      },
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({ data: { organisationId, name: name.trim() } });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-2 border-t border-line pt-6">
      <h2 className="text-xl">New project</h2>
      <div className="flex flex-wrap gap-2">
        <InputText
          aria-label="Project name"
          placeholder="Project name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
          maxLength={80}
        />
        <Button type="submit" label="Create project" icon="pi pi-plus" loading={create.isPending} />
      </div>
      {create.error && <ErrorMessage error={create.error} doing="create the project" />}
    </form>
  );
}
