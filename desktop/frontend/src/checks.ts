/**
 * The class of a checks cell, or of the detail header's Checks or Conflict
 * value, showing value: "passing", "pending", "failing", "conflict" (each
 * with its color), or "" (none).
 */
export const checksClass = (value: string) => (value ? `checks checks-${value}` : "checks");
