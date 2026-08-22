import "./styles/tokens.css";
import "./app.css";

import { installTooltips } from "./components/tooltip";
import { renderAccounts } from "./views/accounts";
import { renderDashboard } from "./views/dashboard";
import { renderDoctorView } from "./views/doctor";
import { renderUsage } from "./views/usage";

type Route = "quota" | "accounts" | "doctor" | "usage";

const routes: Record<
  Route,
  { label: string; render: (el: HTMLElement, param?: string) => void }
> = {
  quota: { label: "Quota", render: renderDashboard },
  usage: { label: "Usage", render: renderUsage },
  accounts: { label: "Accounts", render: renderAccounts },
  doctor: { label: "Doctor", render: renderDoctorView },
};

// WKWebView draws no native tooltip for `title`, so the app draws its own.
// Installed once at boot rather than per view: the handlers are on the document
// and every view shares them.
installTooltips();

const app = document.querySelector<HTMLElement>("#app");
if (!app) throw new Error("#app not found");

const nav = document.createElement("nav");
nav.className = "topbar";
const main = document.createElement("main");
main.className = "content";
app.replaceChildren(nav, main);

for (const [key, route] of Object.entries(routes)) {
  const tab = document.createElement("button");
  tab.type = "button";
  tab.className = "topbar__tab";
  tab.dataset.route = key;
  tab.textContent = route.label;
  tab.addEventListener("click", () => {
    location.hash = `#${key}`;
  });
  nav.append(tab);
}

/**
 * Splits the hash into a route and a parameter.
 *
 * A view can put state in the hash -- Usage keeps its source there -- so the
 * lookup has to be on the part before the first slash. Testing the whole hash
 * against `routes` sent "#usage/per" silently back to Quota.
 */
function parseHash(hash: string): { route: Route; param?: string } {
  const raw = hash.replace(/^#/, "");
  const slash = raw.indexOf("/");
  const name = (slash < 0 ? raw : raw.slice(0, slash)) as Route;
  const param = slash < 0 ? undefined : raw.slice(slash + 1);
  return { route: name in routes ? name : "quota", param };
}

/** The route currently mounted, so a parameter change does not remount it. */
let mounted: Route | null = null;

function show(): void {
  const { route, param } = parseHash(location.hash);
  for (const tab of nav.querySelectorAll<HTMLElement>(".topbar__tab")) {
    tab.classList.toggle("topbar__tab--active", tab.dataset.route === route);
  }
  // Remounting on every hash change would rebuild the whole page each time a
  // view updated its own parameter, throwing away scroll position and any
  // in-flight work.
  if (route === mounted) return;
  mounted = route;
  routes[route].render(main, param);
}

window.addEventListener("hashchange", show);
show();
