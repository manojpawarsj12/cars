// Runs before first paint (a classic script in <head>): the saved theme, else the system's. app.js wires the toggle.
let saved = null;
try {
  saved = localStorage.getItem("theme");
} catch {} // storage blocked: follow the system
document.documentElement.dataset.theme =
  saved === "light" || saved === "dark" ? saved : matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
