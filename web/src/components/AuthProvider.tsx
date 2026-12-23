import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { getAuthStatus, login, logout, setupAccount } from "../api/generated";
import { ensureAccessToken } from "../api/mutator";
import { requestError } from "../api/errors";
import {
  clearSession,
  hasSession,
  loadRefreshToken,
  saveTokens,
  subscribeSession,
} from "../lib/session";
import { AuthContext } from "./useAuth";

function sessionSnapshot(): boolean {
  return hasSession();
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const loggedIn = useSyncExternalStore(subscribeSession, sessionSnapshot, () => false);
  const [ready, setReady] = useState(false);
  const [setupRequired, setSetupRequired] = useState(false);
  const [error, setError] = useState("");

  const refreshStatus = useCallback(async () => {
    const status = await getAuthStatus();
    setSetupRequired(status.setup_required);
    if (status.setup_required) {
      clearSession();
    }
    return status.setup_required;
  }, []);

  useEffect(() => {
    let cancelled = false;

    async function restore() {
      try {
        if (loadRefreshToken()) {
          try {
            await ensureAccessToken();
          } catch {
            clearSession();
          }
        }
        await refreshStatus();
        if (!cancelled) {
          setError("");
        }
      } catch (err) {
        if (!cancelled) {
          setError(requestError(err, "Could not reach the server."));
        }
      } finally {
        if (!cancelled) {
          setReady(true);
        }
      }
    }

    void restore();
    return () => {
      cancelled = true;
    };
  }, [refreshStatus]);

  const logIn = useCallback(async (password: string) => {
    const tokens = await login({ password });
    saveTokens(tokens);
    setSetupRequired(false);
  }, []);

  const setUp = useCallback(async (password: string) => {
    const tokens = await setupAccount({ password });
    saveTokens(tokens);
    setSetupRequired(false);
  }, []);

  const logOut = useCallback(async () => {
    const refreshToken = loadRefreshToken();
    try {
      if (refreshToken) {
        await logout({ refresh_token: refreshToken });
      }
    } finally {
      clearSession();
    }
  }, []);

  const value = useMemo(
    () => ({
      ready,
      loggedIn,
      setupRequired,
      error,
      refreshStatus,
      logIn,
      setUp,
      logOut,
    }),
    [ready, loggedIn, setupRequired, error, refreshStatus, logIn, setUp, logOut],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
