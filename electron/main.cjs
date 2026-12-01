"use strict";

const { app, BrowserWindow, Menu, dialog, shell } = require("electron");
const os = require("node:os");
const path = require("node:path");
const { pathToFileURL } = require("node:url");

const isMac = process.platform === "darwin";
let runningServer = null;
let mainWindow = null;

async function bootServer() {
  const dist = path.join(__dirname, "..", "dist", "src");
  const { loadConfig } = await import(pathToFileURL(path.join(dist, "config.js")).href);
  const { Store } = await import(pathToFileURL(path.join(dist, "store.js")).href);
  const { startServer } = await import(pathToFileURL(path.join(dist, "server.js")).href);

  const home = os.homedir();
  const env = process.env;
  const { config, warnings } = await loadConfig(env, home, process.platform);
  const ctx = {
    home,
    platform: process.platform,
    env,
    config,
    now: new Date(),
  };
  const store = new Store(config.dataDir || path.join(home, ".agentferry"));
  await store.load();
  return {
    server: await startServer({ ctx, store, port: 0, autoScan: false }),
    warnings,
  };
}

function buildMenu() {
  const template = [];
  if (isMac) {
    template.push({
      label: app.name,
      submenu: [
        { role: "about" },
        { type: "separator" },
        { role: "hide" },
        { role: "hideOthers" },
        { role: "unhide" },
        { type: "separator" },
        { role: "quit" },
      ],
    });
  }
  template.push({
    label: "File",
    submenu: [
      {
        label: "Rescan local agents",
        accelerator: "CmdOrCtrl+Shift+R",
        click: () => void triggerScan(),
      },
      ...(isMac ? [] : [{ type: "separator" }, { role: "quit" }]),
    ],
  });
  template.push({
    label: "View",
    submenu: [
      { role: "reload" },
      { role: "toggleDevTools" },
      { type: "separator" },
      { role: "resetZoom" },
      { role: "zoomIn" },
      { role: "zoomOut" },
      { type: "separator" },
      { role: "togglefullscreen" },
    ],
  });
  template.push({
    role: "help",
    submenu: [
      {
        label: "AgentFerry on GitHub",
        click: () => void shell.openExternal("https://github.com/agentferry/agentferry"),
      },
      {
        label: "Adapter guide",
        click: () =>
          void shell.openExternal("https://github.com/agentferry/agentferry/blob/main/docs/ADAPTERS.md"),
      },
    ],
  });
  Menu.setApplicationMenu(Menu.buildFromTemplate(template));
}

async function triggerScan() {
  if (!runningServer) return;
  try {
    await fetch(`${runningServer.url}/api/scan`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: "{}",
    });
    mainWindow?.webContents.executeJavaScript(
      "window.dispatchEvent(new CustomEvent('agentferry:scan-started'))",
    );
  } catch {
    // The dashboard's own button remains available.
  }
}

function createWindow(url) {
  mainWindow = new BrowserWindow({
    width: 1380,
    height: 900,
    minWidth: 960,
    minHeight: 620,
    backgroundColor: "#0a0d0c",
    title: "AgentFerry",
    show: false,
    autoHideMenuBar: !isMac,
    webPreferences: {
      preload: path.join(__dirname, "preload.cjs"),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });

  mainWindow.once("ready-to-show", () => mainWindow?.show());
  mainWindow.loadURL(url);
  mainWindow.webContents.setWindowOpenHandler(({ url: target }) => {
    if (/^https?:/i.test(target)) void shell.openExternal(target);
    return { action: "deny" };
  });
  mainWindow.webContents.on("will-navigate", (event, target) => {
    if (!target.startsWith(url)) {
      event.preventDefault();
      if (/^https?:/i.test(target)) void shell.openExternal(target);
    }
  });
  mainWindow.on("closed", () => {
    mainWindow = null;
  });
}

if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on("second-instance", () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore();
      mainWindow.focus();
    }
  });

  app.whenReady().then(async () => {
    app.setAppUserModelId("com.agentferry.app");
    try {
      const { server, warnings } = await bootServer();
      runningServer = server;
      buildMenu();
      createWindow(server.url);
      if (warnings?.length) {
        dialog.showMessageBox({
          type: "warning",
          title: "AgentFerry configuration",
          message: "The local configuration has warnings.",
          detail: warnings.join("\n"),
        });
      }
    } catch (error) {
      dialog.showErrorBox(
        "AgentFerry could not start",
        error instanceof Error ? `${error.message}\n\n${error.stack ?? ""}` : String(error),
      );
      app.quit();
    }

    app.on("activate", () => {
      if (BrowserWindow.getAllWindows().length === 0 && runningServer) {
        createWindow(runningServer.url);
      }
    });
  });

  app.on("window-all-closed", () => {
    if (!isMac) app.quit();
  });

  app.on("before-quit", () => {
    if (runningServer) {
      void runningServer.close();
      runningServer = null;
    }
  });
}
