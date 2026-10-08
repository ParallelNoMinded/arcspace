import { Landing } from "../components/Landing";

interface Props {
  requirementsInput: string;
  onRequirementsChange: (v: string) => void;
  onAnalyze: (text: string) => void;
  onFileNameChange?: (name: string | null) => void;
  onOpenAgent: () => void;
  projectName?: string;
  onProjectNameChange?: (v: string) => void;
  onOpenProjects?: () => void;
  architectName?: string;
  onArchitectNameChange?: (v: string) => void;
}

export function LandingPage({ requirementsInput, onRequirementsChange, onAnalyze, onFileNameChange, onOpenAgent, projectName, onProjectNameChange, onOpenProjects, architectName, onArchitectNameChange }: Props) {
  return (
    <Landing
      requirementsInput={requirementsInput}
      onRequirementsChange={onRequirementsChange}
      onAnalyze={onAnalyze}
      onFileNameChange={onFileNameChange}
      onOpenAgent={onOpenAgent}
      projectName={projectName}
      onProjectNameChange={onProjectNameChange}
      onOpenProjects={onOpenProjects}
      architectName={architectName}
      onArchitectNameChange={onArchitectNameChange}
    />
  );
}
