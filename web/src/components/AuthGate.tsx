import { Navigate, Outlet, useRouterState } from "@tanstack/react-router";
import { useAuth } from "./useAuth";
import Shell from "./shell/Shell";

export function AuthGate() {
  const auth = useAuth();
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const onSetup = pathname === "/setup";
  const onLogin = pathname === "/login";

  if (!auth.ready) {
    return <p className="px-5 py-10">Loading…</p>;
  }

  if (auth.setupRequired && !onSetup) {
    return <Navigate to="/setup" />;
  }

  if (!auth.setupRequired && !auth.loggedIn && !onLogin) {
    return <Navigate to="/login" />;
  }

  if (auth.loggedIn && (onSetup || onLogin)) {
    return <Navigate to="/scratchpad" />;
  }

  if (!auth.loggedIn) {
    return <Outlet />;
  }

  return (
    <Shell>
      <Outlet />
    </Shell>
  );
}
