import { Match, Switch, onMount } from "solid-js";
import "./styles/tokens.css";
import "./styles/base.css";
import "./styles/shell.css";
import "./styles/home.css";
import "./styles/browser.css";
import "./styles/views.css";
import Sidebar from "./components/Sidebar";
import RightPanel from "./components/RightPanel";
import Overlays from "./components/Overlays";
import TransferDock from "./components/TransferDock";
import Connect from "./views/Connect";
import Home from "./views/Home";
import Browser from "./views/Browser";
import Transfers from "./views/Transfers";
import SettingsView from "./views/Settings";
import Category from "./views/Category";
import TopBar from "./components/TopBar";
import { view } from "./stores/nav";
import { activeDevice, readyDevice } from "./stores/devices";
import { wire } from "./lib/wire";
import { applyStartParams } from "./lib/deeplink";

export default function App() {
  onMount(() => {
    applyStartParams(window.location.search);
    wire();
  });
  const needsPhone = () => (view() === "home" || view() === "browse" || view() === "category") && !readyDevice();
  const panel = () => view() !== "settings";

  return (
    <div class="app" classList={{ "no-panel": !panel() }}>
      <Sidebar />
      <main class="main">
        <Switch>
          <Match when={needsPhone()}>
            <TopBar title={view() === "home" ? "Home" : "Browse"} />
            <div class="content"><Connect device={activeDevice()} /></div>
          </Match>
          <Match when={view() === "home"}><Home /></Match>
          <Match when={view() === "browse"}><Browser /></Match>
          <Match when={view() === "category"}><Category /></Match>
          <Match when={view() === "transfers"}><Transfers /></Match>
          <Match when={view() === "settings"}><SettingsView /></Match>
        </Switch>
      </main>
      {panel() && <RightPanel />}
      <TransferDock />
      <Overlays />
    </div>
  );
}
