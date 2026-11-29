import { cn } from "../../lib/utils";
import { agentTone } from "../../lib/agent-tone";
import { AgentAvatar } from "../AgentAvatar";

/**
 * A team agent's harness as its brand mark. Decorative by default because the
 * surfaces that show it also name the harness in text; pass `label` where the
 * mark stands alone so screen readers still hear which agent it is.
 */
export function HarnessMark({ provider, label, className }: { provider: string; label?: string; className?: string }) {
	return (
		<span
			{...(label ? { role: "img", "aria-label": label, title: label } : { "aria-hidden": true })}
			className={cn("inline-flex size-4 shrink-0 items-center justify-center", className)}
			data-harness={provider}
		>
			<AgentAvatar decorative provider={provider} className="size-full" />
		</span>
	);
}

/**
 * The harness as a small tinted pill: its mark, then its name (and model) in
 * the harness's tone, so agents on different harnesses read apart at a glance.
 */
export function HarnessChip({ provider, label, className }: { provider: string; label: string; className?: string }) {
	const tone = agentTone(provider);
	return (
		<span
			className={cn("inline-flex h-5 max-w-full items-center gap-1 rounded-full px-1.5 align-middle text-xs font-medium", className)}
			data-harness={provider}
			style={{ color: tone, backgroundColor: `color-mix(in oklch, ${tone} 14%, transparent)` }}
		>
			<HarnessMark provider={provider} className="size-3.5" />
			<span className="truncate">{label}</span>
		</span>
	);
}
