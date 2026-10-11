import { AnalyzerOverlay } from "../components/AnalyzerOverlay";

interface Props {
  thoughts: string[];
  activeThoughtIdx: number;
  thoughtProgress: number;
  loadingError: string | null;
  onStop?: () => void;
}

export function AnalyzingPage({ thoughts, activeThoughtIdx, thoughtProgress, loadingError, onStop }: Props) {
  return (
    <AnalyzerOverlay
      thoughts={thoughts}
      activeThoughtIdx={activeThoughtIdx}
      thoughtProgress={thoughtProgress}
      loadingError={loadingError}
      onStop={onStop}
    />
  );
}
