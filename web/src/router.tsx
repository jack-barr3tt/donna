import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { Root } from "./Root";
import { Activity } from "./pages/activity";
import { Approvals } from "./pages/approvals";
import { CaptureDetail } from "./pages/capture";
import { ClarificationThread } from "./pages/clarification";
import { Clarifications } from "./pages/clarifications";
import { Followups } from "./pages/followups";
import { Inbox } from "./pages/inbox";
import { Login } from "./pages/login";
import { Memory } from "./pages/memory";
import { Settings } from "./pages/settings";
import { Setup } from "./pages/setup";

const rootRoute = createRootRoute({
  component: Root,
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  beforeLoad: () => {
    throw redirect({ to: "/inbox" });
  },
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: Login,
});

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/setup",
  component: Setup,
});

const inboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox",
  component: Inbox,
});

const captureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox/$captureId",
  component: CaptureDetail,
});

const approvalsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/approvals",
  component: Approvals,
});

const activityRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/activity",
  component: Activity,
});

const followupsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/followups",
  component: Followups,
});

const clarificationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/clarifications",
  component: Clarifications,
});

const clarificationRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/clarifications/$captureId",
  component: ClarificationThread,
});

const memoryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/memory",
  component: Memory,
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  validateSearch: (search: Record<string, unknown>): { oauth?: "ok" | "error" } => ({
    oauth: search.oauth === "ok" || search.oauth === "error" ? search.oauth : undefined,
  }),
  component: Settings,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  loginRoute,
  setupRoute,
  inboxRoute,
  captureRoute,
  approvalsRoute,
  activityRoute,
  followupsRoute,
  clarificationsRoute,
  clarificationRoute,
  memoryRoute,
  settingsRoute,
]);

export const router = createRouter({
  routeTree,
  scrollRestoration: true,
  defaultPreloadStaleTime: 0,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
