import React from "react";
import ReactDOM from "react-dom/client";
import  App  from "./App.tsx";
import "./style.css";
import '@awesome.me/webawesome/dist/styles/webawesome.css';
// pages.html sets wa-theme-shoelace/wa-palette-shoelace; those classes only work
// when this stylesheet is loaded.
import '@awesome.me/webawesome/dist/styles/themes/shoelace.css';
// Size calibration shared with the Go app (static/css/webawesome-base.css)
import '../../static/css/webawesome-base.css';
import "@awesome.me/webawesome/dist/webawesome.js";
import { setIconPath } from "@awesome.me/webawesome/dist/webawesome.js";

// RapidForge serves Web Awesome from static/vendor so the page builder works
// air-gapped; icons are the vendored Bootstrap Icons copy (see migrateui.md).
setIconPath("/static/vendor/webawesome/3.15.0/icons");

ReactDOM.createRoot(document.getElementById("app")!).render(
  <React.StrictMode>
      <App />
  </React.StrictMode>
);
