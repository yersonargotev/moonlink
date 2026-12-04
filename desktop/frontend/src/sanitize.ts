import DOMPurify from "dompurify";

/**
 * sanitize makes GitHub's bodyHTML safe to insert: DOMPurify drops
 * scripts, event handlers, and javascript: URLs, and MoonLink also drops
 * what could load or submit elsewhere or restyle the app (frames, forms,
 * style sheets, base URLs). Links stay; the app opens them in the default
 * browser (see links.ts).
 */
export function sanitize(html: string): string {
  return DOMPurify.sanitize(html, {
    FORBID_TAGS: ["form", "iframe", "frame", "object", "embed", "style", "link", "meta", "base"],
    FORBID_ATTR: ["formaction", "action"],
  });
}
