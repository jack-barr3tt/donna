import { createContext, useContext } from "react";

export type AuthContextValue = {
  ready: boolean;
  loggedIn: boolean;
  setupRequired: boolean;
  error: string;
  refreshStatus: () => Promise<boolean>;
  logIn: (password: string) => Promise<void>;
  setUp: (password: string) => Promise<void>;
  logOut: () => Promise<void>;
};

export const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) {
    throw new Error("useAuth requires AuthProvider");
  }
  return value;
}
