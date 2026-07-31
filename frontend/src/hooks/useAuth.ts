import { useEffect, useState } from "react";
import { fetchMe } from "../services/api";

export interface AuthInfo {
  email: string;
  role: string;
}

export function useAuth(): { auth: AuthInfo | null; isAdmin: boolean; loading: boolean } {
  const [auth, setAuth] = useState<AuthInfo | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    fetchMe()
      .then((me) => {
        if (!cancelled) setAuth(me);
      })
      .catch(() => {
        if (!cancelled) setAuth(null);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  return { auth, isAdmin: auth?.role === "admin", loading };
}
