import { AnalyzerOverlay } from "../components/AnalyzerOverlay";

interface Props {
  thoughts: string[];
  activeThoughtIdx: number;
  thoughtProgress: number;
  loadingError: string | null;
}

export function AnalyzingPage({ thoughts, activeThoughtIdx, thoughtProgress, loadingError }: Props) {
  return (
    <AnalyzerOverlay
      thoughts={thoughts}
      activeThoughtIdx={activeThoughtIdx}
      thoughtProgress={thoughtProgress}
      loadingError={loadingError}
    />
  );
}
