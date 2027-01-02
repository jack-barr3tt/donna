import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { Root } from "./Root";
import { Thread } from "./pages/thread";
import { Followups } from "./pages/followups";
import { Login } from "./pages/login";
import { Memory } from "./pages/memory";
import { Review } from "./pages/review";
import { Scratchpad } from "./pages/scratchpad";
import { Settings } from "./pages/settings";
import { SettingsInference } from "./pages/settings/SettingsInference";
import { SettingsUsage } from "./pages/settings/SettingsUsage";
import { TokenUsage } from "./pages/settings/TokenUsage";
import { ToolUsage } from "./pages/settings/ToolUsage";
import { SettingsRobots } from "./pages/settings/SettingsRobots";
import { SettingsRegistry } from "./pages/settings/SettingsRegistry";
import { SettingsTools } from "./pages/settings/SettingsTools";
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

const chatRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/chats",
  component: Thread,
});

const threadRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/chats/$threadId",
  component: Thread,
});

const legacyChatRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/chat",
  beforeLoad: () => {
    throw redirect({ to: "/chats" });
  },
});

const legacyThreadRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/chat/$threadId",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/chats/$threadId", params: { threadId: params.threadId } });
  },
});

const reviewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/review",
  component: Review,
});

const historyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/history",
  beforeLoad: () => {
    throw redirect({ to: "/chats" });
  },
});

const followupsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/followups",
  beforeLoad: () => {
    throw redirect({ to: "/settings/followups" });
  },
});

const memoryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/memory",
  beforeLoad: () => {
    throw redirect({ to: "/settings/memory" });
  },
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  component: Settings,
});

const settingsIndexRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/",
  beforeLoad: () => {
    throw redirect({ to: "/settings/tools" });
  },
});

const settingsInferenceRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/inference",
  component: SettingsInference,
});

const settingsUsageRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/usage",
  component: SettingsUsage,
});

const settingsUsageIndexRoute = createRoute({
  getParentRoute: () => settingsUsageRoute,
  path: "/",
  component: TokenUsage,
});

const settingsUsageToolsRoute = createRoute({
  getParentRoute: () => settingsUsageRoute,
  path: "/tools",
  component: ToolUsage,
});

const settingsMemoryRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/memory",
  component: Memory,
});

const settingsFollowupsRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/followups",
  component: Followups,
});

const settingsRobotsRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/robots",
  component: SettingsRobots,
});

const settingsToolsRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/tools",
  validateSearch: (search: Record<string, unknown>): { oauth?: "ok" | "error" } => ({
    oauth: search.oauth === "ok" || search.oauth === "error" ? search.oauth : undefined,
  }),
  component: SettingsTools,
});

const settingsRegistryRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/registry",
  component: SettingsRegistry,
});

const settingsRegistryCategoryRoute = createRoute({
  getParentRoute: () => settingsRoute,
  path: "/registry/$category",
  component: SettingsRegistry,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  loginRoute,
  setupRoute,
  scratchpadRoute,
  chatRoute,
  threadRoute,
  legacyChatRoute,
  legacyThreadRoute,
  reviewRoute,
  historyRoute,
  followupsRoute,
  memoryRoute,
  settingsRoute.addChildren([
    settingsIndexRoute,
    settingsToolsRoute,
    settingsRegistryRoute,
    settingsRegistryCategoryRoute,
    settingsRobotsRoute,
    settingsInferenceRoute,
    settingsUsageRoute.addChildren([settingsUsageIndexRoute, settingsUsageToolsRoute]),
    settingsMemoryRoute,
    settingsFollowupsRoute,
  ]),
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
