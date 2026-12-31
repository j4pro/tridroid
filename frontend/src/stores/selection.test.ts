import { describe, it, expect } from "vitest";
import { createRoot } from "solid-js";
import { createSelection } from "./selection";

describe("selection", () => {
  it("click, shift-range and cmd-toggle behave like Finder", () => {
    createRoot((dispose) => {
      const s = createSelection(() => 10);
      s.click(2);
      s.range(5);
      expect(s.selected()).toEqual([2, 3, 4, 5]);
      s.toggle(3);
      expect(s.selected()).toEqual([2, 4, 5]);
      dispose();
    });
  });
  it("range works backwards from the anchor and all/clear cover everything", () => {
    createRoot((dispose) => {
      const s = createSelection(() => 4);
      s.click(3);
      s.range(1);
      expect(s.selected()).toEqual([1, 2, 3]);
      s.all();
      expect(s.selected()).toEqual([0, 1, 2, 3]);
      expect(s.isSelected(2)).toBe(true);
      s.clear();
      expect(s.selected()).toEqual([]);
      dispose();
    });
  });
  it("move steps the cursor and extends with shift", () => {
    createRoot((dispose) => {
      const s = createSelection(() => 5);
      s.click(1);
      s.move(1, false);
      expect(s.selected()).toEqual([2]);
      s.move(1, true);
      expect(s.selected()).toEqual([2, 3]);
      s.move(-5, false);
      expect(s.selected()).toEqual([0]);
      dispose();
    });
  });
});
