"use client";

import { Input, Label } from "./ui";

// Minimal JSON Schema shape we render. Anything we don't recognize falls back
// to a JSON textarea so no tool is ever un-callable.
export interface JSONSchema {
  type?: string | string[];
  properties?: Record<string, JSONSchema>;
  required?: string[];
  enum?: unknown[];
  items?: JSONSchema;
  description?: string;
  format?: string;
}

function primaryType(s: JSONSchema): string {
  if (Array.isArray(s.type)) return s.type.find((t) => t !== "null") ?? "string";
  return s.type ?? (s.enum ? "string" : "object");
}

/** hasObjectProperties reports whether a schema is a flat object we can render. */
export function hasObjectProperties(schema: unknown): boolean {
  const s = schema as JSONSchema | undefined;
  return !!s && !!s.properties && Object.keys(s.properties).length > 0;
}

/**
 * SchemaForm renders one input per top-level property of an object schema and
 * reports values (correctly typed) via onChange. Complex properties
 * (arrays/objects) get a JSON textarea.
 */
export function SchemaForm({
  schema,
  values,
  onChange,
}: {
  schema: unknown;
  values: Record<string, unknown>;
  onChange: (next: Record<string, unknown>) => void;
}) {
  const s = (schema ?? {}) as JSONSchema;
  const props = s.properties ?? {};
  const required = new Set(s.required ?? []);

  const set = (name: string, value: unknown) => {
    const next = { ...values };
    if (value === undefined || value === "") delete next[name];
    else next[name] = value;
    onChange(next);
  };

  const names = Object.keys(props);
  if (names.length === 0) {
    return <p className="text-sm text-[var(--color-muted-fg)]">This tool takes no arguments.</p>;
  }

  return (
    <div className="space-y-3">
      {names.map((name) => {
        const prop = props[name];
        const type = primaryType(prop);
        const isRequired = required.has(name);
        const labelEl = (
          <Label htmlFor={`arg-${name}`} className="flex items-center gap-1">
            {name}
            {isRequired && <span className="text-[var(--color-danger)]">*</span>}
            <span className="font-normal text-[var(--color-muted-fg)]">· {type}</span>
          </Label>
        );

        if (prop.enum && prop.enum.length > 0) {
          return (
            <div key={name} className="space-y-1">
              {labelEl}
              <select
                id={`arg-${name}`}
                className="h-10 w-full rounded-[var(--radius)] border bg-transparent px-3 text-sm focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
                value={(values[name] as string) ?? ""}
                onChange={(e) => set(name, e.target.value)}
              >
                <option value="">—</option>
                {prop.enum.map((opt) => (
                  <option key={String(opt)} value={String(opt)}>{String(opt)}</option>
                ))}
              </select>
              {prop.description && <FieldHint text={prop.description} />}
            </div>
          );
        }

        if (type === "boolean") {
          return (
            <label key={name} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={Boolean(values[name])}
                onChange={(e) => set(name, e.target.checked)}
              />
              {name}{isRequired && <span className="text-[var(--color-danger)]">*</span>}
              {prop.description && <span className="text-[var(--color-muted-fg)]">— {prop.description}</span>}
            </label>
          );
        }

        if (type === "integer" || type === "number") {
          return (
            <div key={name} className="space-y-1">
              {labelEl}
              <Input
                id={`arg-${name}`}
                type="number"
                step={type === "integer" ? "1" : "any"}
                value={values[name] === undefined ? "" : String(values[name])}
                onChange={(e) => set(name, e.target.value === "" ? undefined : Number(e.target.value))}
              />
              {prop.description && <FieldHint text={prop.description} />}
            </div>
          );
        }

        if (type === "string") {
          return (
            <div key={name} className="space-y-1">
              {labelEl}
              <Input
                id={`arg-${name}`}
                value={(values[name] as string) ?? ""}
                onChange={(e) => set(name, e.target.value)}
              />
              {prop.description && <FieldHint text={prop.description} />}
            </div>
          );
        }

        // Fallback: arrays / nested objects → JSON textarea.
        return (
          <div key={name} className="space-y-1">
            {labelEl}
            <textarea
              id={`arg-${name}`}
              className="h-20 w-full rounded-[var(--radius)] border bg-transparent p-2 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-[var(--color-primary)]"
              placeholder={`JSON ${type}`}
              value={typeof values[name] === "string" ? (values[name] as string) : values[name] === undefined ? "" : JSON.stringify(values[name])}
              onChange={(e) => {
                const raw = e.target.value;
                try {
                  set(name, raw === "" ? undefined : JSON.parse(raw));
                } catch {
                  // Keep the raw text so the user can finish typing; it just
                  // won't be a valid value until it parses.
                  set(name, raw);
                }
              }}
            />
            {prop.description && <FieldHint text={prop.description} />}
          </div>
        );
      })}
    </div>
  );
}

function FieldHint({ text }: { text: string }) {
  return <p className="text-xs text-[var(--color-muted-fg)]">{text}</p>;
}
