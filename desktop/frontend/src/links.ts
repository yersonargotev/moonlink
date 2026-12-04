import type { MouseEvent } from "react";
import type { Api } from "./api";

/**
 * A click handler for the whole window: a click on any link never
 * navigates the app; an http(s) or mailto link opens in the default
 * browser instead, any other (an anchor, a relative path) does nothing.
 */
export function openLinksOutside(api: Api) {
  return (e: MouseEvent) => {
    const link = (e.target as Element | null)?.closest?.("a[href]");
    if (!(link instanceof HTMLAnchorElement)) return;
    e.preventDefault();
    if (/^(https?|mailto):/i.test(link.getAttribute("href") ?? "")) void api.OpenURL(link.href);
  };
}
