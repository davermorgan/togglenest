import { http, HttpResponse } from "msw";
import type { Account, InviteCode } from "../api/generated/identity";
import type { CreatedSdkKey, Flag, FlagChange, NewFlag, Project, SdkKey } from "../api/generated/flags";

// An in-memory identity and flags API, enough for the web app's tests: it
// checks what the real services check where a test depends on it.

const problem = (status: number, code: string, title = code) =>
  HttpResponse.json(
    { type: `/problems/${code.replaceAll("_", "-")}`, title, status, code },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );

export const orgId = "01940000-0000-7000-8000-00000000000a";

export class FakeApi {
  account: Account | undefined;
  operator = false;
  validCodes = new Set(["ABCD-EFGH-JKMN"]);
  projects: Project[] = [];
  flags = new Map<string, Flag[]>();
  keys = new Map<string, SdkKey[]>();
  inviteCodes: InviteCode[] = [];
  updates: FlagChange[] = [];
  private seq = 0;

  joined(name = "Sam Rivera"): this {
    this.account = {
      id: "sam",
      displayName: name,
      operator: this.operator,
      createdAt: "2026-12-01T10:00:00Z",
      organisations: [{ id: orgId, name: "Sam's Shop", role: "owner" }],
    };
    return this;
  }

  withProject(name = "Web shop"): Project {
    const p: Project = {
      id: `01940000-0000-7000-8000-0000000001${String(this.seq++).padStart(2, "0")}`,
      organisationId: orgId,
      name,
      environments: [
        { key: "development", name: "Development" },
        { key: "production", name: "Production" },
      ],
      createdAt: "2026-12-01T10:00:00Z",
    };
    this.projects.push(p);
    this.flags.set(p.id, []);
    this.keys.set(p.id, []);
    return p;
  }

  withFlag(projectId: string, flag: Partial<Flag> & { key: string }): Flag {
    const f: Flag = {
      name: flag.key,
      description: "",
      type: "boolean",
      variants: { on: true, off: false },
      environments: {
        development: { enabled: false, variant: "on" },
        production: { enabled: false, variant: "on" },
      },
      version: 1,
      createdAt: "2026-12-01T10:00:00Z",
      updatedAt: "2026-12-01T10:00:00Z",
      ...flag,
    };
    this.flags.get(projectId)?.push(f);
    return f;
  }

  handlers() {
    return [
      http.get("*/api/identity/me", () => (this.account ? HttpResponse.json(this.account) : problem(404, "not_joined"))),
      http.post("*/api/identity/me", async ({ request }) => {
        const body = (await request.json()) as { displayName: string; organisationName?: string; inviteCode?: string };
        if (this.account) return problem(409, "already_joined");
        if (!this.operator && !body.inviteCode) return problem(403, "invite_required");
        if (!this.operator && !this.validCodes.has(body.inviteCode ?? "")) return problem(403, "invite_invalid");
        this.joined(body.displayName);
        return HttpResponse.json(this.account, { status: 201 });
      }),
      http.get("*/api/identity/invite-codes", () =>
        this.operator ? HttpResponse.json({ items: this.inviteCodes }) : problem(403, "not_operator"),
      ),
      http.post("*/api/identity/invite-codes", async ({ request }) => {
        const body = (await request.json()) as { note?: string };
        const code: InviteCode = {
          code: `NEWC-ODE${this.seq++}-XYZW`,
          createdAt: "2026-12-14T10:00:00Z",
          expiresAt: "2026-12-28T10:00:00Z",
          ...(body.note && { note: body.note }),
        };
        this.inviteCodes.unshift(code);
        return HttpResponse.json(code, { status: 201 });
      }),

      http.get("*/api/flags/projects", ({ request }) => {
        const org = new URL(request.url).searchParams.get("organisationId");
        if (org !== orgId) return problem(403, "not_member");
        return HttpResponse.json({ items: this.projects });
      }),
      http.post("*/api/flags/projects", async ({ request }) => {
        const body = (await request.json()) as { name: string };
        return HttpResponse.json(this.withProject(body.name), { status: 201 });
      }),
      http.get("*/api/flags/projects/:projectId", ({ params }) => {
        const p = this.projects.find((x) => x.id === params.projectId);
        return p ? HttpResponse.json(p) : problem(404, "not_found");
      }),
      http.get("*/api/flags/projects/:projectId/flags", ({ params }) =>
        HttpResponse.json({ items: this.flags.get(String(params.projectId)) ?? [] }),
      ),
      http.post("*/api/flags/projects/:projectId/flags", async ({ params, request }) => {
        const body = (await request.json()) as NewFlag;
        const list = this.flags.get(String(params.projectId)) ?? [];
        if (list.some((f) => f.key === body.key)) return problem(409, "flag_exists");
        const f = this.withFlag(String(params.projectId), {
          key: body.key,
          name: body.name ?? body.key,
          type: body.type,
          variants: body.variants,
          environments: {
            development: { enabled: false, variant: body.defaultVariant },
            production: { enabled: false, variant: body.defaultVariant },
          },
        });
        return HttpResponse.json(f, { status: 201 });
      }),
      http.put("*/api/flags/projects/:projectId/flags/:flagKey", async ({ params, request }) => {
        const body = (await request.json()) as FlagChange;
        this.updates.push(body);
        const list = this.flags.get(String(params.projectId)) ?? [];
        const i = list.findIndex((f) => f.key === params.flagKey);
        const current = list[i];
        if (!current) return problem(404, "not_found");
        if (current.version !== body.version) return problem(409, "version_conflict");
        const next: Flag = { ...current, environments: body.environments, version: current.version + 1 };
        list[i] = next;
        return HttpResponse.json(next);
      }),
      http.delete("*/api/flags/projects/:projectId/flags/:flagKey", ({ params }) => {
        const list = this.flags.get(String(params.projectId)) ?? [];
        this.flags.set(
          String(params.projectId),
          list.filter((f) => f.key !== params.flagKey),
        );
        return new HttpResponse(null, { status: 204 });
      }),
      http.get("*/api/flags/projects/:projectId/sdk-keys", ({ params }) =>
        HttpResponse.json({ items: this.keys.get(String(params.projectId)) ?? [] }),
      ),
      http.post("*/api/flags/projects/:projectId/sdk-keys", async ({ params, request }) => {
        const body = (await request.json()) as { environment: string; name: string };
        const secret = `tn_${"ab".repeat(24)}`;
        const k: CreatedSdkKey = {
          id: `01940000-0000-7000-8000-0000000002${String(this.seq++).padStart(2, "0")}`,
          environment: body.environment,
          name: body.name,
          hint: secret.slice(0, 9),
          createdAt: "2026-12-14T10:00:00Z",
          secret,
        };
        const { secret: _secret, ...stored } = k;
        this.keys.get(String(params.projectId))?.push(stored);
        return HttpResponse.json(k, { status: 201 });
      }),
      http.delete("*/api/flags/projects/:projectId/sdk-keys/:keyId", ({ params }) => {
        const list = this.keys.get(String(params.projectId)) ?? [];
        this.keys.set(
          String(params.projectId),
          list.filter((k) => k.id !== params.keyId),
        );
        return new HttpResponse(null, { status: 204 });
      }),
    ];
  }
}
