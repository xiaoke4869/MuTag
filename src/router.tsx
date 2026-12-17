import { createRootRoute, createRoute, createRouter, RouterProvider } from "@tanstack/react-router";

import { AppShell } from "./components/AppShell";
import { LibraryPage } from "./pages/LibraryPage";
import { ScanPage } from "./pages/ScanPage";
import { DownloadsPage } from "./pages/DownloadsPage";
import { SettingsPage } from "./pages/SettingsPage";

const rootRoute = createRootRoute({ component: AppShell });

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  validateSearch: (s: Record<string, unknown>) => ({
    view: s.view === "albums" || s.view === "artists" ? s.view : undefined,
    group: typeof s.group === "string" ? s.group : undefined,
  }) as { view?: "artists" | "albums"; group?: string },
  component: LibraryPage,
});

const scanRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/scan",
  component: ScanPage,
});

const downloadsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/downloads",
  component: DownloadsPage,
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  component: SettingsPage,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  scanRoute,
  downloadsRoute,
  settingsRoute,
]);

export const router = createRouter({ routeTree });

export function MainWindow() {
  return <RouterProvider router={router} />;
}

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
