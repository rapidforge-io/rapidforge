// Web Awesome is served from static/vendor so RapidForge works air-gapped.
// Icons are not bundled with the library; point it at our vendored Bootstrap
// Icons copy (the icon set Shoelace 2 shipped, so existing names still work).
import { setIconPath } from '/static/vendor/webawesome/3.15.0/utilities/base-path.js';

setIconPath('/static/vendor/webawesome/3.15.0/icons');
