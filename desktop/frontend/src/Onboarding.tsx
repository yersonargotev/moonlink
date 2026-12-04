import type { Onboarding as OnboardingData } from "./api";

// What each onboarding reason (internal/desktop's Onboarding* constants)
// tells the user.
const reasons: Record<string, { heading: string; text: string }> = {
  "gh-missing": {
    heading: "Install the GitHub CLI",
    text: "MoonLink reads GitHub through gh, and could not find it on your login shell's PATH or in Homebrew.",
  },
  "gh-login": {
    heading: "Log in to GitHub",
    text: "gh is installed but not logged in to any GitHub account.",
  },
  "no-profile": {
    heading: "Set up a profile",
    text: "MoonLink has no profile yet: a GitHub account and the organizations it reaches.",
  },
};

interface Props {
  onboarding: OnboardingData;
  onCheckAgain(): void;
}

/** Shown instead of the Panes until MoonLink can work. */
export default function Onboarding({ onboarding, onCheckAgain }: Props) {
  const r = reasons[onboarding.reason] ?? { heading: "Set up MoonLink", text: "" };
  return (
    <main className="onboarding">
      <div className="titlebar" />
      <div className="onboarding-card">
        <h1>{r.heading}</h1>
        <p>{r.text}</p>
        <p>Run this in a terminal, then check again:</p>
        <code className="command">moonlink setup</code>
        {onboarding.detail && (
          <details>
            <summary>Details</summary>
            <pre>{onboarding.detail}</pre>
          </details>
        )}
        <button type="button" onClick={onCheckAgain}>Check again</button>
      </div>
    </main>
  );
}
