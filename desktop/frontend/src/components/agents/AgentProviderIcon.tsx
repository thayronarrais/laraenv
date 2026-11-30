import { Code2, Sparkles, type LucideIcon } from "lucide-react";

type ProviderIcon = { tile: string } & ({ src: string } | { Glyph: LucideIcon });

const defaultIcon = { Glyph: Code2, tile: "bg-white text-slate-900 p-[3px]" };
const providerIcons = new Map<string, ProviderIcon>([
  ["claude", { src: "/agents/claude.svg", tile: "bg-transparent p-[2px]" }],
  ["codex", { src: "/agents/codex.webp", tile: "bg-white" }],
  ["kimi", { Glyph: Sparkles, tile: "bg-black text-white p-[2px]" }],
  ["opencode", defaultIcon],
]);

export default function AgentProviderIcon({ provider, compact = false }: { provider: string; compact?: boolean }) {
  const icon = providerIcons.get(provider) ?? defaultIcon;
  return (
    <span
      aria-hidden="true"
      className={`inline-flex shrink-0 items-center justify-center overflow-hidden rounded-md ${icon.tile} ${compact ? "h-5 w-5" : "h-8 w-8"}`}
    >
      {"src" in icon
        ? <img src={icon.src} alt="" draggable={false} className="h-full w-full object-contain" />
        : <icon.Glyph className="h-full w-full" strokeWidth={1.8} />}
    </span>
  );
}
