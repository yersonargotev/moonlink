import { describe, expect, it } from "vitest";
import { labelColors } from "./labels";

describe("labelColors", () => {
  it("draws a Label's pill in its GitHub color, with black text on a light one and white on a dark one, as GitHub does", () => {
    expect(labelColors("ffffff")).toEqual({ background: "#ffffff", color: "#000000" });
    expect(labelColors("a2eeef")).toEqual({ background: "#a2eeef", color: "#000000" }); // enhancement
    expect(labelColors("FBCA04")).toEqual({ background: "#FBCA04", color: "#000000" });
    expect(labelColors("000000")).toEqual({ background: "#000000", color: "#ffffff" });
    expect(labelColors("0075ca")).toEqual({ background: "#0075ca", color: "#ffffff" }); // documentation
    expect(labelColors("7057ff")).toEqual({ background: "#7057ff", color: "#ffffff" }); // good first issue
    expect(labelColors("d73a4a")).toEqual({ background: "#d73a4a", color: "#ffffff" }); // bug
  });

  it("leaves a color that is not 6-digit hex to the stylesheet", () => {
    expect(labelColors("")).toBeUndefined();
    expect(labelColors("red")).toBeUndefined();
    expect(labelColors("12345g")).toBeUndefined();
  });
});
