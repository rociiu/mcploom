import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { SchemaForm, hasObjectProperties } from "./schema-form";

// Harness that surfaces the current values so assertions can read them.
function Harness({ schema }: { schema: unknown }) {
  const [values, setValues] = useState<Record<string, unknown>>({});
  return (
    <>
      <SchemaForm schema={schema} values={values} onChange={setValues} />
      <pre data-testid="values">{JSON.stringify(values)}</pre>
    </>
  );
}

const petSchema = {
  type: "object",
  required: ["name"],
  properties: {
    name: { type: "string" },
    age: { type: "integer" },
    vaccinated: { type: "boolean" },
    status: { type: "string", enum: ["available", "sold"] },
  },
};

describe("hasObjectProperties", () => {
  it("detects object schemas with properties", () => {
    expect(hasObjectProperties(petSchema)).toBe(true);
    expect(hasObjectProperties({ type: "array" })).toBe(false);
    expect(hasObjectProperties(undefined)).toBe(false);
  });
});

describe("SchemaForm", () => {
  it("renders an input per property and types values correctly", async () => {
    const user = userEvent.setup();
    render(<Harness schema={petSchema} />);

    await user.type(screen.getByLabelText(/name/i), "Rex");
    await user.type(screen.getByLabelText(/age/i), "3");
    await user.click(screen.getByLabelText(/vaccinated/i));
    await user.selectOptions(screen.getByLabelText(/status/i), "sold");

    const values = JSON.parse(screen.getByTestId("values").textContent || "{}");
    expect(values).toEqual({ name: "Rex", age: 3, vaccinated: true, status: "sold" });
    // age must be a number, not a string.
    expect(typeof values.age).toBe("number");
  });

  it("shows a friendly message when there are no arguments", () => {
    render(<Harness schema={{ type: "object", properties: {} }} />);
    expect(screen.getByText(/takes no arguments/i)).toBeInTheDocument();
  });

  it("marks required fields", () => {
    render(<Harness schema={petSchema} />);
    // The required 'name' field renders an asterisk in its label.
    const nameLabel = screen.getByText("name").closest("label");
    expect(nameLabel?.textContent).toContain("*");
  });
});

// Silence act() noise from state updates outside user events, if any.
vi.spyOn(console, "error").mockImplementation(() => {});
