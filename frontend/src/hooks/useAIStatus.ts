import { useState, useEffect } from "react";
import { logger } from "../utils/logger";
import { fetchAIStatus, AIProvider } from "../services/api";

export interface AIStatus {
  providers: AIProvider[];
  activeProvider: string | null;
  loading: boolean;
  hasWorkingProvider: boolean;
}

export function useAIStatus(): AIStatus {
  const [providers, setProviders] = useState<AIProvider[]>([]);
  const [activeProvider, setActiveProvider] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const fetchStatus = async () => {
      try {
        const data = await fetchAIStatus();
        setProviders(data);
        const working = data.find((p: AIProvider) => p.configured && !p.lastError);
        setActiveProvider(working ? working.name : null);
      } catch (err) {
        logger.warn("Failed to fetch AI status", err);
      } finally {
        setLoading(false);
      }
    };

    fetchStatus();
    const interval = setInterval(fetchStatus, 30000);
    return () => clearInterval(interval);
  }, []);

  return { providers, activeProvider, loading, hasWorkingProvider: !!activeProvider };
}