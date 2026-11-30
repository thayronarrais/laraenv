// @vitest-environment jsdom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { describe, expect, it } from "vitest";
import AgentProviderIcon from "../AgentProviderIcon";

(globalThis as any).IS_REACT_ACT_ENVIRONMENT = true;

describe("AgentProviderIcon", () => {
  it.each([
    ["claude", "/agents/claude.svg"],
    ["codex", "/agents/codex.webp"],
  ])("renders the bundled %s icon in the launcher and usage bar", (provider, src) => {
    const host = document.createElement("div");
    const root = createRoot(host);
    for (const compact of [false, true]) {
      act(() => root.render(<AgentProviderIcon provider={provider} compact={compact} />));
      const image = host.querySelector("img");
      expect(image?.getAttribute("src")).toBe(src);
      expect(image?.alt).toBe("");
      expect(host.firstElementChild?.getAttribute("aria-hidden")).toBe("true");
      expect(host.firstElementChild?.classList.contains(compact ? "h-5" : "h-8")).toBe(true);
      expect(host.firstElementChild?.classList.contains(compact ? "w-5" : "w-8")).toBe(true);
    }
    act(() => root.unmount());
  });

  it.each(["kimi", "opencode", "unknown"])("renders a decorative glyph for %s", (provider) => {
    const host = document.createElement("div");
    const root = createRoot(host);
    act(() => root.render(<AgentProviderIcon provider={provider} />));
    expect(host.querySelector("img")).toBeNull();
    expect(host.querySelector("svg")).toBeTruthy();
    expect(host.firstElementChild?.getAttribute("aria-hidden")).toBe("true");
    expect(host.firstElementChild?.classList.contains("h-8")).toBe(true);
    act(() => root.unmount());
  });

});
