import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { Root } from "./Root";
import { CaptureDetail } from "./pages/capture";
import { History } from "./pages/history";
import { Followups } from "./pages/followups";
import { Login } from "./pages/login";
import { Memory } from "./pages/memory";
import { Review } from "./pages/review";
import { Scratchpad } from "./pages/scratchpad";
import { Settings } from "./pages/settings";
import { Setup } from "./pages/setup";

const rootRoute = createRootRoute({
  component: Root,
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  beforeLoad: () => {
    throw redirect({ to: "/scratchpad" });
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

const scratchpadRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/scratchpad",
  component: Scratchpad,
});

const inboxRedirectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox",
  beforeLoad: () => {
    throw redirect({ to: "/scratchpad" });
  },
});

const captureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/captures/$captureId",
  component: CaptureDetail,
});

const inboxCaptureRedirectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox/$captureId",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/captures/$captureId", params: { captureId: params.captureId } });
  },
});

const reviewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/review",
  component: Review,
});

const approvalsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/approvals",
  beforeLoad: () => {
    throw redirect({ to: "/review" });
  },
});

const historyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/history",
  component: History,
});

const activityRedirectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/activity",
  beforeLoad: () => {
    throw redirect({ to: "/history" });
  },
});

const followupsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/followups",
  component: Followups,
});

const clarificationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/clarifications",
  beforeLoad: () => {
    throw redirect({ to: "/review" });
  },
});

const clarificationRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/clarifications/$captureId",
  beforeLoad: () => {
    throw redirect({ to: "/review" });
  },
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
  scratchpadRoute,
  inboxRedirectRoute,
  captureRoute,
  inboxCaptureRedirectRoute,
  reviewRoute,
  approvalsRoute,
  historyRoute,
  activityRedirectRoute,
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
