// Runs before first paint (a classic script in <head>): the saved theme, else the system's. app.js wires the toggle.
let saved = null;
try {
  saved = localStorage.getItem("theme");
} catch {} // storage blocked: follow the system
const chosen = saved === "light" || saved === "dark";
document.documentElement.dataset.theme = chosen ? saved : matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
if (chosen) document.documentElement.dataset.saved = ""; // app.js: the visitor picked one, so ignore system changes
