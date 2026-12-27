import { http, HttpResponse } from "msw";
import type { Account, FoundAccountDetail, FoundOrganisationDetail, InviteCode, Member, NewNotice, Notice, OperatorAction, Role, TeamInvite } from "../api/generated/identity";
import type {
  CreatedSdkKey,
  EvaluationCount,
  Flag,
  FlagChange,
  LimitsChange,
  NewFlag,
  OrganisationLimits,
  Project,
  SdkKey,
} from "../api/generated/flags";

// An in-memory identity and flags API, enough for the web app's tests: it
// checks what the real services check where a test depends on it.

const problem = (status: number, code: string, title = code) =>
  HttpResponse.json(
    { type: `/problems/${code.replaceAll("_", "-")}`, title, status, code },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );

export const orgId = "01940000-0000-7000-8000-00000000000a";

export const member = (id: string, displayName: string, role: Role, you = false): Member => ({
  id: id.repeat(24),
  displayName,
  role,
  you,
  joinedAt: "2026-12-01T10:00:00Z",
});

const service = { version: "development", telemetry: false, databaseReachable: true };

export class FakeApi {
  account: Account | undefined;
  operator = false;
  validCodes = new Set(["ABCD-EFGH-JKMN"]);
  projects: Project[] = [];
  flags = new Map<string, Flag[]>();
  keys = new Map<string, SdkKey[]>();
  inviteCodes: InviteCode[] = [];
  updates: FlagChange[] = [];
  actions: OperatorAction[] = [];
  /** The same, that the flags service keeps. */
  keyActions: OperatorAction[] = [];
  /** Everyone and every organisation, as operators find them. */
  everyone: FoundAccountDetail[] = [];
  everywhere: FoundOrganisationDetail[] = [];
  notices: Notice[] = [];
  dismissed: string[] = [];
  /** Every organisation's limits. */
  limits: OrganisationLimits = { defaults: { projects: 10 }, own: {} };
  /** How often apps ask for flags. */
  counts: EvaluationCount[] = [];
  /** Whether removing something can't be finished. */
  flagsDown = false;
  /** The organisations of those who joined with an invite code. */
  joinedOrganisations: string[] = [];
  /** What an operator has to sign in with, if they didn't. */
  stepUp: string | undefined;
  members: Member[] = [];
  teamInvites: TeamInvite[] = [];
  /** The team /join-team's code lets the caller into. */
  team = { id: "01940000-0000-7000-8000-00000000000b", name: "Alex's Team", role: "member" as Role };
  private seq = 0;

  joined(name = "Sam Rivera"): this {
    this.account = {
      id: "sam",
      displayName: name,
      operator: this.operator,
      createdAt: "2026-12-01T10:00:00Z",
      organisations: [{ id: orgId, name: "Sam's Shop", role: "owner" }],
    };
    this.members = [member("a", name, "owner", true)];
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
      http.get("*/api/identity/me", () =>
        this.account ? HttpResponse.json(this.account) : problem(404, "not_joined"),
      ),
      http.post("*/api/identity/me", async ({ request }) => {
        const body = (await request.json()) as {
          displayName: string;
          organisationName?: string;
          inviteCode?: string;
        };
        if (this.account) return problem(409, "already_joined");
        if (!this.operator && !body.inviteCode) return problem(403, "invite_required");
        if (!this.operator && !this.validCodes.has(body.inviteCode ?? "")) return problem(403, "invite_invalid");
        this.joined(body.displayName);
        return HttpResponse.json(this.account, { status: 201 });
      }),
      http.post("*/api/identity/me/organisations", async ({ request }) => {
        const { code } = (await request.json()) as { code: string };
        if (code === "FULL") return problem(409, "organisation_full");
        if (this.account?.organisations.some((o) => o.id === this.team.id)) return problem(409, "already_member");
        if (!this.validCodes.has(code)) return problem(403, "invite_invalid");
        this.account?.organisations.push(this.team);
        return HttpResponse.json(this.team);
      }),
      http.get("*/api/identity/organisations/:org/members", ({ params }) =>
        params.org === orgId ? HttpResponse.json({ items: this.members }) : problem(404, "not_member"),
      ),
      http.put("*/api/identity/organisations/:org/members/:id", async ({ params, request }) => {
        const { role } = (await request.json()) as { role: Role };
        this.members = this.members.map((m) => (m.id === params.id ? { ...m, role } : m));
        return HttpResponse.json(this.members.find((m) => m.id === params.id));
      }),
      http.delete("*/api/identity/organisations/:org/members/:id", ({ params }) => {
        if (this.members.find((m) => m.id === params.id)?.you && this.account) this.account.organisations = [];
        this.members = this.members.filter((m) => m.id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
      http.get("*/api/identity/organisations/:org/invites", () => HttpResponse.json({ items: this.teamInvites })),
      http.post("*/api/identity/organisations/:org/invites", async ({ request }) => {
        const body = (await request.json()) as { role: Role; note?: string };
        const invite: TeamInvite = {
          id: `01940000-0000-7000-8000-0000000003${String(this.seq++).padStart(2, "0")}`,
          code: "TEAM-CODE-XYZW",
          createdAt: "2026-12-27T10:00:00Z",
          expiresAt: "2027-01-03T10:00:00Z",
          ...body,
        };
        this.teamInvites.unshift(invite);
        return HttpResponse.json(invite, { status: 201 });
      }),
      http.delete("*/api/identity/organisations/:org/invites/:id", ({ params }) => {
        this.teamInvites = this.teamInvites.filter((i) => i.id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
      http.get("*/api/identity/operator", () => {
        if (!this.operator) return problem(403, "not_operator");
        if (this.stepUp === undefined) return new HttpResponse(null, { status: 204 });
        return HttpResponse.json(
          { type: "/problems/step-up-required", title: "Sign in again", status: 403, code: "step_up_required", acrValues: this.stepUp },
          { status: 403 },
        );
      }),
      http.get("*/api/identity/operator/actions", ({ request }) => {
        const from = Number(new URL(request.url).searchParams.get("cursor") ?? 0);
        const next = from + 2 < this.actions.length ? String(from + 2) : null;
        return HttpResponse.json({ items: this.actions.slice(from, from + 2), nextCursor: next });
      }),
      http.get("*/api/identity/operator/accounts", ({ request }) => {
        const params = new URL(request.url).searchParams;
        const from = Number(params.get("cursor") ?? 0);
        const search = params.get("search")?.toLowerCase() ?? "";
        const found = this.everyone.filter((a) => a.id === search || a.displayName.toLowerCase().startsWith(search));
        const next = from + 2 < found.length ? String(from + 2) : null;
        return HttpResponse.json({ items: found.slice(from, from + 2), nextCursor: next });
      }),
      http.get("*/api/identity/operator/account", ({ request }) => {
        const id = new URL(request.url).searchParams.get("id");
        const a = this.everyone.find((x) => x.id === id);
        return a ? HttpResponse.json(a) : problem(404, "not_joined");
      }),
      http.get("*/api/identity/operator/organisations", () =>
        HttpResponse.json({ items: this.everywhere, nextCursor: null }),
      ),
      http.get("*/api/identity/operator/organisations/:org", ({ params }) => {
        const o = this.everywhere.find((x) => x.id === params.org);
        return o ? HttpResponse.json(o) : problem(404, "not_member");
      }),
      http.post("*/api/identity/operator/organisations/:org/owners", async ({ params, request }) => {
        const { memberId, reason } = (await request.json()) as {
          memberId: string;
          reason: string;
        };
        const o = this.everywhere.find((x) => x.id === params.org);
        const m = o?.members.find((x) => x.id === memberId);
        if (!o || !m) return problem(404, "not_member");
        if (m.role === "owner") return problem(409, "already_owner", "They're an owner already");
        m.role = "owner";
        this.actions.unshift({
          id: `01940000-0000-7000-8000-0000000005${String(this.seq++).padStart(2, "0")}`,
          action: "owner_made",
          operator: { id: "ops", displayName: "Ops" },
          target: { type: "member", id: `${o.id}/${m.id}` },
          reason,
          at: "2026-12-27T10:00:00Z",
        });
        return HttpResponse.json(o);
      }),
      http.get("*/api/flags/operator/projects", () => HttpResponse.json({ items: this.projects, nextCursor: null })),
      http.get("*/api/flags/operator/projects/:projectId/flags", ({ params }) =>
        HttpResponse.json({
          items: (this.flags.get(String(params.projectId)) ?? []).map((f) => ({
            key: f.key,
            name: f.name,
            type: f.type,
            updatedAt: f.updatedAt,
            enabledIn: Object.keys(f.environments).filter((e) => f.environments[e]?.enabled),
          })),
          nextCursor: null,
        }),
      ),
      http.get("*/api/flags/operator/projects/:projectId/sdk-keys", ({ params }) =>
        HttpResponse.json({ items: this.keys.get(String(params.projectId)) ?? [] }),
      ),
      http.post("*/api/flags/operator/sdk-keys/find", async ({ request }) => {
        const { secret } = (await request.json()) as { secret: string };
        for (const project of this.projects) {
          const key = this.keys.get(project.id)?.find((k) => secret.startsWith(k.hint));
          if (key) return HttpResponse.json({ key, project });
        }
        return problem(404, "not_found");
      }),
      http.post("*/api/flags/operator/sdk-keys/:keyId/revoke", async ({ params, request }) => {
        const { reason } = (await request.json()) as { reason: string };
        const key = [...this.keys.values()].flat().find((k) => k.id === params.keyId);
        if (!key) return problem(404, "not_found");
        if (key.revoked) return problem(409, "already_revoked", "That key has already been revoked");
        key.revoked = { at: "2026-12-27T10:00:00Z", reason };
        return HttpResponse.json(key);
      }),
      http.get("*/api/flags/operator/actions", () => HttpResponse.json({ items: this.keyActions, nextCursor: null })),
      ...(["account", "organisations/:org"] as const).flatMap((what) => {
        const path = `*/api/identity/operator/${what}`;
        // Its ID is in the body for an account, and the path for an organisation.
        const find = (id: string) => [...this.everyone, ...this.everywhere].find((x) => x.id === id);
        type Body = { id?: string; reason: string; until?: string };
        return [
          http.post(`${path}/suspend`, async ({ params, request }) => {
            const { id, reason, until } = (await request.json()) as Body;
            const x = find(id ?? String(params.org));
            if (!x) return problem(404, "not_member");
            x.suspended = { reason, ...(until && { until }) };
            return HttpResponse.json(x);
          }),
          http.post(`${path}/lift`, async ({ params, request }) => {
            const x = find(((await request.json()) as Body).id ?? String(params.org));
            if (!x) return problem(404, "not_member");
            delete x.suspended;
            return HttpResponse.json(x);
          }),
          http.post(`${path}/remove`, async ({ params, request }) => {
            const id = ((await request.json()) as Body).id ?? String(params.org);
            const x = find(id);
            if (!x) return problem(404, "not_member");
            if (this.flagsDown) {
              x.removing = true;
              return problem(503, "removal_unfinished", "Try again to finish");
            }
            this.everyone = this.everyone.filter((a) => a.id !== id);
            this.everywhere = this.everywhere.filter((o) => o.id !== id);
            return new HttpResponse(null, { status: 204 });
          }),
        ];
      }),
      http.get("*/api/identity/notices", () =>
        HttpResponse.json({ items: this.notices.filter((n) => !this.dismissed.includes(n.id)) }),
      ),
      http.post("*/api/identity/notices/:id/dismiss", ({ params }) => {
        this.dismissed.push(String(params.id));
        return new HttpResponse(null, { status: 204 });
      }),
      http.get("*/api/identity/operator/notices", () => HttpResponse.json({ items: this.notices })),
      http.post("*/api/identity/operator/notices", async ({ request }) => {
        const n = { id: `01940000-0000-7000-8000-00000000f00${this.notices.length}`, ...((await request.json()) as NewNotice) };
        this.notices.unshift(n);
        return HttpResponse.json(n, { status: 201 });
      }),
      http.put("*/api/identity/operator/notices/:id", async ({ params, request }) => {
        const n = this.notices.find((x) => x.id === params.id);
        if (!n) return problem(404, "not_found");
        return HttpResponse.json(Object.assign(n, await request.json()));
      }),
      http.post("*/api/identity/operator/notices/:id/end", ({ params }) => {
        const n = this.notices.find((x) => x.id === params.id);
        if (!n) return problem(404, "not_found");
        return HttpResponse.json(Object.assign(n, { endsAt: new Date().toISOString() }));
      }),
      http.get("*/api/identity/invite-codes", ({ request }) => {
        if (!this.operator) return problem(403, "not_operator");
        const params = new URL(request.url).searchParams;
        const state = params.get("state");
        const items = this.inviteCodes.filter(
          (c) =>
            (c.note ?? "").startsWith(params.get("note") ?? "") &&
            (!state || state === (c.usedAt ? "used" : c.revokedAt ? "revoked" : "unused")),
        );
        return HttpResponse.json({ items, nextCursor: null });
      }),
      http.post("*/api/identity/operator/invite-codes", async ({ request }) => {
        const body = (await request.json()) as { count: number; note?: string };
        const items = Array.from({ length: body.count }, (): InviteCode => ({
          code: `NEWC-ODE${this.seq++}-XYZW`,
          createdAt: "2026-12-14T10:00:00Z",
          expiresAt: "2099-12-28T10:00:00Z",
          ...(body.note && { note: body.note }),
        }));
        this.inviteCodes.unshift(...items);
        return HttpResponse.json({ items }, { status: 201 });
      }),
      http.post("*/api/identity/operator/invite-codes/revoke", async ({ request }) => {
        const { code } = (await request.json()) as {
          code: string;
          reason: string;
        };
        const c = this.inviteCodes.find((x) => x.code === code);
        if (!c) return problem(404, "not_found");
        if (c.usedAt || c.revokedAt) return problem(409, "invite_spent", "That code has been used");
        c.revokedAt = "2026-12-27T10:00:00Z";
        return HttpResponse.json(c);
      }),
      http.get("*/api/identity/operator/joined", () =>
        HttpResponse.json({
          codes: this.inviteCodes.length,
          joined: this.joinedOrganisations.length,
          organisationIds: this.joinedOrganisations,
        }),
      ),
      http.get("*/api/identity/operator/deployment", () =>
        HttpResponse.json({ service, signUp: "invite", maxMembers: 6, links: [] }),
      ),
      http.get("*/api/flags/operator/deployment", () => HttpResponse.json({ service, limits: {} })),
      http.get("*/api/flags/operator/usage", ({ request }) => {
        const n = new URL(request.url).searchParams.getAll("organisationId").length;
        if (n > 100) return problem(400, "validation_failed");
        return HttpResponse.json({ withProject: n, withSdkKey: 1, evaluating: 1 });
      }),
      http.get("*/api/flags/operator/organisations/:org/limits", () => HttpResponse.json(this.limits)),
      http.put("*/api/flags/operator/organisations/:org/limits", async ({ request }) => {
        this.limits.own = ((await request.json()) as LimitsChange).own;
        return HttpResponse.json(this.limits);
      }),
      http.get("*/api/flags/operator/evaluations", ({ request }) => {
        const query = new URL(request.url).searchParams;
        const days = Number(query.get("days") ?? 7);
        return HttpResponse.json({
          from: days === 7 ? "2026-12-21" : "2026-11-28",
          to: "2026-12-27",
          items: this.counts.map(({ project, ...c }) => ({
            ...c,
            ...(query.get("by") === "project" && { project }),
            days: [...Array<number>(days - 1).fill(0), c.requests],
          })),
        });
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
        const body = (await request.json()) as {
          environment: string;
          name: string;
        };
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
