import { useEffect } from "react";

/**
 * Minimal presence heartbeat hook - no-op for now.
 * In project-estimator this tracks who is editing which entity.
 * This stub prevents build errors without requiring full presence infrastructure.
 */
export function usePresenceHeartbeat(
  entityType: string,
  entityId: string,
  isActive: boolean
) {
  useEffect(() => {
    if (!isActive || !entityId) return;
    
    // In a full implementation, this would:
    // 1. Register presence on mount
    // 2. Send periodic heartbeats
    // 3. Clean up on unmount
    
    const interval = setInterval(() => {
      // heartbeat would go here
    }, 30000);
    
    return () => clearInterval(interval);
  }, [entityType, entityId, isActive]);
}