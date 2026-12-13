import type { Source } from "./api";

/** My work, the Source of every profile's open items (GLOSSARY.md). */
export const myWork: Source = { kind: "my-work", ref: "" };

/** The Source of pinned project ref ("<owner>/<number>"). */
export const projectSource = (ref: string): Source => ({ kind: "project", ref });

/** The Source of pinned repository ref ("<owner>/<name>"). */
export const repoSource = (ref: string): Source => ({ kind: "repo", ref });

/** sourceKey is a string that names s, for keys and comparisons; GitHub compares owners and names case-insensitively. */
export const sourceKey = (s: Source) => `${s.kind}:${s.ref.toLowerCase()}`;

/** sameSource reports whether a and b are the same Source. */
export const sameSource = (a: Source | undefined, b: Source | undefined) => !!a && !!b && sourceKey(a) === sourceKey(b);
