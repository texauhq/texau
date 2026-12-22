import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { InputParameterField } from "./InputParameterField";

afterEach(cleanup);

beforeAll(() => {
  global.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
  Element.prototype.scrollIntoView = vi.fn();
});

describe("InputParameterField multi_select", () => {
  it("renders selected comma-separated values as chips and serializes changes", () => {
    const onChange = vi.fn();

    render(
      <InputParameterField
        param={{
          name: "seniority",
          type: "multi_select",
          choices: [
            { value: "founder", label: "Founder" },
            { value: "director", label: "Director" },
            { value: "vp", label: "VP" },
          ],
        }}
        value="founder"
        onChange={onChange}
        placeholder="Select seniority"
      />
    );

    expect(screen.getByText("Founder")).toBeTruthy();

    fireEvent.click(screen.getByRole("combobox", { name: "Select seniority" }));
    fireEvent.click(screen.getByText("Director"));

    expect(onChange).toHaveBeenCalledWith('["founder","director"]');
  });

  it("preserves commas inside industry values via JSON array serialization", () => {
    const onChange = vi.fn();
    const label = "Glass, Ceramics And Concrete Manufacturing";
    const value = "glass, ceramics and concrete manufacturing";

    render(
      <InputParameterField
        param={{
          name: "industries",
          type: "multi_select",
          choices: [{ value, label }],
        }}
        value={JSON.stringify([value])}
        onChange={onChange}
        placeholder="Select industries"
      />
    );

    expect(screen.getByText(label)).toBeTruthy();

    fireEvent.click(screen.getByRole("combobox", { name: "Select industries" }));
    fireEvent.click(screen.getAllByText(label)[1]);

    expect(onChange).toHaveBeenCalledWith("");
  });

  it("hides unselected options on large lists until the user types", () => {
    const onChange = vi.fn();
    const choices = Array.from({ length: 120 }, (_, i) => ({
      value: `industry_${i}`,
      label: i === 42 ? "Software Development" : `Industry ${i}`,
    }));

    render(
      <InputParameterField
        param={{
          name: "industries",
          type: "multi_select",
          choices,
        }}
        value=""
        onChange={onChange}
        placeholder="Select industries"
      />
    );

    fireEvent.click(screen.getByRole("combobox", { name: "Select industries" }));
    expect(screen.getByText("Type to search 120 options...")).toBeTruthy();
    expect(screen.queryByText("Software Development")).toBeNull();

    fireEvent.change(screen.getByPlaceholderText("Type to search 120 options..."), {
      target: { value: "software" },
    });
    expect(screen.getByText("Software Development")).toBeTruthy();
  });
});
