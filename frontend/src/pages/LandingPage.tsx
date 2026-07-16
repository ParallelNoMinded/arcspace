import { Landing } from "../components/Landing";

interface Props {
  requirementsInput: string;
  onRequirementsChange: (v: string) => void;
  onAnalyze: (text: string) => void;
  onOpenAgent: () => void;
}

export function LandingPage({ requirementsInput, onRequirementsChange, onAnalyze, onOpenAgent }: Props) {
  return (
    <Landing
      requirementsInput={requirementsInput}
      onRequirementsChange={onRequirementsChange}
      onAnalyze={onAnalyze}
      onOpenAgent={onOpenAgent}
    />
  );
}
