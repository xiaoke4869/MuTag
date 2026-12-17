import React from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import "./style.css";
import { applyTheme } from "./lib/desktop";

if (location.search === "?mini=1") document.documentElement.dataset.miniPlayer = "true";

// Only the main window needs the router and the library screens.
const App = location.search === "?mini=1"
  ? React.lazy(() => import("./components/MiniPlayer").then(m => ({ default: m.MiniPlayer })))
  : React.lazy(() => import("./router").then(m => ({ default: m.MainWindow })));

applyTheme();
window.addEventListener("storage", e => { if (e.key === "mutag-theme") applyTheme(); });

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 5000,
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});

createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <React.Suspense fallback={null}><App /></React.Suspense>
    </QueryClientProvider>
  </React.StrictMode>,
);
