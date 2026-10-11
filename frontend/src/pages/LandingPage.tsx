import { Landing } from "../components/Landing";
import type { LandingNavTarget } from "../components/LandingNav";
import type { PrdSource } from "../domain/prd";
import type { SectionTab } from "../types";

interface Props {
  requirementsInput: string;
  onRequirementsChange: (v: string) => void;
  onAnalyze: (text: string) => void;
  onFileNameChange?: (name: string | null) => void;
  onPrdSourceChange?: (source: PrdSource | null) => void;
  prdSource?: PrdSource | null;
  projectName?: string;
  onProjectNameChange?: (v: string) => void;
  architectName?: string;
  onArchitectNameChange?: (v: string) => void;
  onNavigateSection: (section: SectionTab, opts?: LandingNavTarget) => void;
  onOpenFriction: () => void;
  onGoToProjects: () => void;
}

export function LandingPage({ requirementsInput, onRequirementsChange, onAnalyze, onFileNameChange, onPrdSourceChange, prdSource, projectName, onProjectNameChange, architectName, onArchitectNameChange, onNavigateSection, onOpenFriction, onGoToProjects }: Props) {
  return (
    <Landing
      requirementsInput={requirementsInput}
      onRequirementsChange={onRequirementsChange}
      onAnalyze={onAnalyze}
      onFileNameChange={onFileNameChange}
      onPrdSourceChange={onPrdSourceChange}
      prdSource={prdSource}
      projectName={projectName}
      onProjectNameChange={onProjectNameChange}
      architectName={architectName}
      onArchitectNameChange={onArchitectNameChange}
      onNavigateSection={onNavigateSection}
      onOpenFriction={onOpenFriction}
      onGoToProjects={onGoToProjects}
    />
  );
}
