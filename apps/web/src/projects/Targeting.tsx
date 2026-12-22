import { Button } from "primereact/button";
import { Dialog } from "primereact/dialog";
import { Message } from "primereact/message";
import { useState, type FormEvent } from "react";
import { Operator, type Flag, type FlagEnvironment, type Rollout, type Rule, type Serve } from "../api/generated/flags";
import {
  formatValues,
  hatchedPercent,
  hatchedRollout,
  operatorLabels,
  parseValues,
  settingProblems,
  toPercent,
  toWeight,
} from "./rules";

// Edits one environment's targeting for a flag (ADR 0027): rules, tried in
// order, and what everyone else gets. On and off stay on the switch.

type ConditionDraft = { attribute: string; operator: Operator; text: string };
type RuleDraft = { name: string; conditions: ConditionDraft[]; serve: Serve };

type Props = {
  flag: Flag;
  environment: string;
  setting: FlagEnvironment;
  saving: boolean;
  error?: string | undefined;
  onSave: (setting: FlagEnvironment) => void;
  onHide: () => void;
};

const field = "rounded-md border border-line bg-white p-2";

export function Targeting({ flag, environment, setting, saving, error, onSave, onHide }: Props) {
  const variants = Object.keys(flag.variants);
  const booleans = booleanVariants(flag);
  const [rules, setRules] = useState<RuleDraft[]>(() => (setting.rules ?? []).map(toDraft));
  const [fallback, setFallback] = useState<Serve>(() =>
    setting.rollout ? { rollout: setting.rollout } : { variant: setting.variant },
  );

  const built = rules.map(fromDraft);
  const problems = settingProblems(built, fallback.rollout);

  const setRule = (i: number, rule: RuleDraft) => setRules(rules.map((r, j) => (j === i ? rule : r)));
  const move = (i: number, by: number) => {
    const next = [...rules];
    const [r] = next.splice(i, 1);
    next.splice(i + by, 0, r!);
    setRules(next);
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (problems.length > 0) return;
    const out: FlagEnvironment = {
      enabled: setting.enabled,
      variant: fallback.variant ?? setting.variant,
      ...(fallback.rollout && { rollout: fallback.rollout }),
      ...(built.length > 0 && { rules: built }),
    };
    onSave(out);
  };

  return (
    <Dialog
      header={`Targeting for ${flag.key} in ${environment}`}
      visible
      onHide={onHide}
      className="w-full max-w-3xl"
    >
      <form onSubmit={submit} className="flex flex-col gap-5">
        <p className="text-sm text-ink-soft">
          When the flag's on, the first rule that matches the app's evaluation context decides. Everyone else gets
          the default below. While it's off, it stays in the nest for everyone.
        </p>
        <Message
          severity="info"
          text="What you type here is stored with the flag, and everyone in the project can see it. Use IDs rather than people's details where you can."
        />

        {rules.length === 0 && <p className="text-sm text-ink-soft">No rules yet: everyone gets the default.</p>}
        <ol className="flex flex-col gap-4">
          {rules.map((rule, i) => (
            <li key={i} className="rounded-lg border border-line p-4">
              <div className="mb-3 flex items-center gap-2">
                <label className="flex flex-1 items-center gap-2 text-sm font-medium">
                  Rule {i + 1}
                  <input
                    aria-label={`Rule ${i + 1} name`}
                    value={rule.name}
                    maxLength={100}
                    placeholder="What it's for, e.g. Our team"
                    onChange={(e) => setRule(i, { ...rule, name: e.target.value })}
                    className={`${field} flex-1 font-normal`}
                  />
                </label>
                <Button type="button" icon="pi pi-arrow-up" text aria-label={`Move rule ${i + 1} up`} disabled={i === 0} onClick={() => move(i, -1)} />
                <Button
                  type="button"
                  icon="pi pi-arrow-down"
                  text
                  aria-label={`Move rule ${i + 1} down`}
                  disabled={i === rules.length - 1}
                  onClick={() => move(i, 1)}
                />
                <Button
                  type="button"
                  icon="pi pi-trash"
                  text
                  severity="danger"
                  aria-label={`Remove rule ${i + 1}`}
                  onClick={() => setRules(rules.filter((_, j) => j !== i))}
                />
              </div>

              <p className="mb-2 text-sm text-ink-soft">When all of these match:</p>
              <ul className="flex flex-col gap-2">
                {rule.conditions.map((c, k) => {
                  const label = `Rule ${i + 1} condition ${k + 1}`;
                  const setCondition = (next: ConditionDraft) =>
                    setRule(i, { ...rule, conditions: rule.conditions.map((x, m) => (m === k ? next : x)) });
                  return (
                    <li key={k} className="flex flex-wrap items-center gap-2">
                      <input
                        aria-label={`${label} attribute`}
                        value={c.attribute}
                        maxLength={100}
                        placeholder="email"
                        onChange={(e) => setCondition({ ...c, attribute: e.target.value })}
                        className={`${field} w-36 font-mono`}
                      />
                      <select
                        aria-label={`${label} operator`}
                        value={c.operator}
                        onChange={(e) => setCondition({ ...c, operator: e.target.value as Operator })}
                        className={field}
                      >
                        {Object.values(Operator).map((op) => (
                          <option key={op} value={op}>
                            {operatorLabels[op]}
                          </option>
                        ))}
                      </select>
                      <input
                        aria-label={`${label} values`}
                        value={c.text}
                        placeholder={c.operator === "endsWith" ? "@example.com" : "pro, team"}
                        onChange={(e) => setCondition({ ...c, text: e.target.value })}
                        className={`${field} min-w-40 flex-1`}
                      />
                      <Button
                        type="button"
                        icon="pi pi-times"
                        text
                        aria-label={`Remove ${label.toLowerCase()}`}
                        disabled={rule.conditions.length === 1}
                        onClick={() => setRule(i, { ...rule, conditions: rule.conditions.filter((_, m) => m !== k) })}
                      />
                    </li>
                  );
                })}
              </ul>
              <Button
                type="button"
                label="Add condition"
                icon="pi pi-plus"
                text
                size="small"
                disabled={rule.conditions.length >= 10}
                onClick={() => setRule(i, { ...rule, conditions: [...rule.conditions, newCondition()] })}
              />
              <div className="mt-3 flex flex-col gap-2">
                <span className="text-sm text-ink-soft">Serve:</span>
                <ServeEditor
                  label={`Rule ${i + 1}`}
                  variants={variants}
                  booleans={booleans}
                  serve={rule.serve}
                  onChange={(serve) => setRule(i, { ...rule, serve })}
                />
              </div>
            </li>
          ))}
        </ol>
        <div>
          <Button
            type="button"
            label="Add rule"
            icon="pi pi-plus"
            size="small"
            outlined
            disabled={rules.length >= 25}
            onClick={() => setRules([...rules, { name: "", conditions: [newCondition()], serve: { variant: booleans?.on ?? variants[0]! } }])}
          />
        </div>

        <fieldset className="flex flex-col gap-2 rounded-lg border border-line p-4">
          <legend className="px-1 text-sm font-medium">Everyone else</legend>
          <ServeEditor label="Everyone else" variants={variants} booleans={booleans} serve={fallback} onChange={setFallback} />
        </fieldset>

        <small className="text-ink-soft">
          Values are separated by commas. For "is one of" and "is none of", numbers and true or false match numbers and
          booleans; put quotes round them to match text. A rollout needs the app to send a <code>targetingKey</code>,
          which keeps each user in the same share.
        </small>
        {problems.length > 0 && (
          <ul className="list-inside list-disc text-sm text-beak" aria-label="Problems">
            {problems.map((p) => (
              <li key={p}>{p}</li>
            ))}
          </ul>
        )}
        {error && <Message severity="error" text={error} />}
        <div className="flex justify-end gap-2">
          <Button type="button" label="Cancel" text onClick={onHide} />
          <Button type="submit" label="Save targeting" loading={saving} disabled={problems.length > 0} />
        </div>
      </form>
    </Dialog>
  );
}

type Booleans = { on: string; off: string };

// A boolean flag's variants for true and false, so its rollout can be a
// share that's hatched.
function booleanVariants(flag: Flag): Booleans | undefined {
  if (flag.type !== "boolean") return undefined;
  const names = Object.keys(flag.variants);
  const on = names.find((v) => flag.variants[v] === true);
  const off = names.find((v) => flag.variants[v] === false);
  return on && off ? { on, off } : undefined;
}

function ServeEditor({
  label,
  variants,
  booleans,
  serve,
  onChange,
}: {
  label: string;
  variants: string[];
  booleans?: Booleans | undefined;
  serve: Serve;
  onChange: (serve: Serve) => void;
}) {
  const mode = serve.rollout ? "rollout" : "variant";
  const setMode = (next: string) => {
    if (next === mode) return;
    if (next === "variant") {
      onChange({ variant: booleans?.on ?? variants[0]! });
    } else {
      onChange({ rollout: booleans ? hatchedRollout(10, booleans.on, booleans.off) : evenRollout(variants) });
    }
  };

  return (
    <div className="flex flex-wrap items-center gap-2">
      <select aria-label={`${label} serves`} value={mode} onChange={(e) => setMode(e.target.value)} className={field}>
        <option value="variant">{booleans ? "one answer" : "one variant"}</option>
        <option value="rollout">{booleans ? "hatched for a share" : "a rollout"}</option>
      </select>
      {serve.rollout === undefined ? (
        <select
          aria-label={`${label} variant`}
          value={serve.variant}
          onChange={(e) => onChange({ variant: e.target.value })}
          className={field}
        >
          {variants.map((v) => (
            <option key={v} value={v}>
              {booleans ? (v === booleans.on ? `${v}: hatched` : v === booleans.off ? `${v}: in the nest` : v) : v}
            </option>
          ))}
        </select>
      ) : booleans && hatchedPercent(serve.rollout, booleans.on) !== undefined ? (
        <label className="flex items-center gap-2 text-sm">
          Hatched for
          <input
            type="number"
            aria-label={`${label} hatched percent`}
            min={0}
            max={100}
            step={0.1}
            value={hatchedPercent(serve.rollout, booleans.on)}
            onChange={(e) => onChange({ rollout: hatchedRollout(Number(e.target.value), booleans.on, booleans.off) })}
            className={`${field} w-24`}
          />
          % of users; the rest stay in the nest.
        </label>
      ) : (
        <RolloutEditor label={label} variants={variants} rollout={serve.rollout} onChange={(rollout) => onChange({ rollout })} />
      )}
    </div>
  );
}

function RolloutEditor({
  label,
  variants,
  rollout,
  onChange,
}: {
  label: string;
  variants: string[];
  rollout: Rollout;
  onChange: (rollout: Rollout) => void;
}) {
  const weight = (v: string) => rollout.find((s) => s.variant === v)?.weight ?? 0;
  // Keep the order shares were saved in, so nobody moves between variants
  // when the weights don't change; new variants go at the end.
  const order = [...rollout.map((s) => s.variant).filter((v) => variants.includes(v)), ...variants.filter((v) => !rollout.some((s) => s.variant === v))];
  const total = toPercent(rollout.reduce((sum, s) => sum + s.weight, 0));
  return (
    <div className="flex flex-wrap items-center gap-3">
      {order.map((v) => (
        <label key={v} className="flex items-center gap-1 text-sm">
          <span className="font-mono">{v}</span>
          <input
            type="number"
            aria-label={`${label} ${v} percent`}
            min={0}
            max={100}
            step={0.1}
            value={toPercent(weight(v))}
            onChange={(e) =>
              onChange(order.map((name) => ({ variant: name, weight: name === v ? toWeight(Number(e.target.value)) : weight(name) })))
            }
            className={`${field} w-20`}
          />
          %
        </label>
      ))}
      <span className={`text-sm ${total === 100 ? "text-ink-soft" : "text-beak"}`}>Total {total}%</span>
    </div>
  );
}

function evenRollout(variants: string[]): Rollout {
  const share = Math.floor(1000 / variants.length);
  return variants.map((v, i) => ({ variant: v, weight: i === 0 ? 1000 - share * (variants.length - 1) : share }));
}

function newCondition(): ConditionDraft {
  return { attribute: "", operator: "in", text: "" };
}

function toDraft(r: Rule): RuleDraft {
  return {
    name: r.name ?? "",
    conditions: r.conditions.map((c) => ({ attribute: c.attribute, operator: c.operator, text: formatValues(c.operator, c.values) })),
    serve: r.serve,
  };
}

function fromDraft(r: RuleDraft): Rule {
  const name = r.name.trim();
  return {
    ...(name && { name }),
    conditions: r.conditions.map((c) => ({
      attribute: c.attribute.trim(),
      operator: c.operator,
      values: parseValues(c.operator, c.text),
    })),
    serve: r.serve,
  };
}
