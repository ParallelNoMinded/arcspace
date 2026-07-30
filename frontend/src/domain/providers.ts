import { Brain, Cpu, Globe } from "lucide-react";
import type { LucideIcon } from "lucide-react";

export const PROVIDER_ICONS: Record<string, LucideIcon> = {
  claude: Brain,
  nvidia: Cpu,
  github_models: Cpu,
  openrouter: Globe,
  ollama: Cpu,
  groq: Cpu,
};
