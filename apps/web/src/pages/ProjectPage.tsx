import { TabPanel, TabView } from "primereact/tabview";
import { Link, useParams } from "react-router";
import { ErrorMessage } from "../api/ErrorMessage";
import { useGetProject } from "../api/generated/flags";
import { Loading } from "../app/RequireAuth";
import { SuspendedOrganisation } from "../app/Suspended";
import { FlagTable } from "../projects/FlagTable";
import { SdkKeys } from "../projects/SdkKeys";

// A project: its flags, and the SDK keys apps evaluate them with.
export function ProjectPage() {
  const { projectId = "" } = useParams();
  const project = useGetProject(projectId);
  if (project.isPending) return <Loading label="Loading the project" />;
  if (project.error) return <ErrorMessage error={project.error} doing="load the project" />;
  const p = project.data;
  return (
    <section className="flex flex-col gap-4">
      <Link to={`/organisations/${p.organisationId}`} className="text-sm text-link underline">
        All projects
      </Link>
      <h1 className="text-3xl">{p.name}</h1>
      <SuspendedOrganisation organisationId={p.organisationId} />
      <TabView>
        <TabPanel header="Flags">
          <FlagTable project={p} />
        </TabPanel>
        <TabPanel header="SDK keys">
          <SdkKeys project={p} />
        </TabPanel>
      </TabView>
    </section>
  );
}
