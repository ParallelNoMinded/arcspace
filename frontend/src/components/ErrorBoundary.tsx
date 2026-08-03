import React from "react";

interface Props {
  children: React.ReactNode;
  fallback?: React.ReactNode;
}

interface State {
  hasError: boolean;
  error: Error | null;
}

export class ErrorBoundary extends React.Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { hasError: false, error: null };
  }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, info: React.ErrorInfo) {
    console.error("[ErrorBoundary]", error.message, error.stack);
    console.error("[ErrorBoundary] componentStack:", info.componentStack);
  }

  render() {
    if (this.state.hasError) {
      return this.props.fallback ?? (
        <div className="flex items-center justify-center min-h-screen bg-page text-secondary font-mono text-xs p-8">
          <div className="max-w-md text-center space-y-4">
            <div className="text-red-400 text-lg font-bold">Something went wrong</div>
            <pre className="text-muted text-[12.5px] whitespace-pre-wrap">{this.state.error?.message}</pre>
            <button
              onClick={() => { this.setState({ hasError: false, error: null }); window.location.reload(); }}
              className="px-4 py-2 bg-cyan-950 border border-cyan-800/60 rounded text-cyan-400 text-[13.75px] cursor-pointer hover:bg-cyan-900 transition-colors"
            >
              Reload
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
