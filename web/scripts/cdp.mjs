// Minimal Chrome DevTools Protocol driver shared by the screenshot and E2E
// scripts. No npm packages: Node 22+ provides fetch and WebSocket.
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

export const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

export async function launchChrome() {
  const chromePath = process.env.CHROME ?? "C:/Program Files/Google/Chrome/Application/chrome.exe";
  const profile = mkdtempSync(join(tmpdir(), "shopclass-cdp-"));
  const port = 9300 + Math.floor(Math.random() * 500);
  const chrome = spawn(chromePath, [
    "--headless=new", "--disable-gpu", "--hide-scrollbars", "--no-first-run",
    `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`, "about:blank",
  ], { stdio: "ignore" });

  let socketUrl = "";
  for (let attempt = 0; attempt < 50 && !socketUrl; attempt++) {
    try {
      const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
      socketUrl = list.find((entry) => entry.type === "page")?.webSocketDebuggerUrl ?? "";
    } catch { /* Chrome still starting */ }
    if (!socketUrl) await sleep(200);
  }
  if (!socketUrl) throw new Error("Chrome did not expose a debugging target");

  const socket = new WebSocket(socketUrl);
  await new Promise((ready) => socket.addEventListener("open", ready, { once: true }));
  let nextId = 0;
  const pending = new Map();
  const listeners = new Set();
  socket.addEventListener("message", (event) => {
    const message = JSON.parse(event.data);
    if (message.id && pending.has(message.id)) {
      const { resolve, reject } = pending.get(message.id);
      pending.delete(message.id);
      if (message.error) reject(new Error(message.error.message));
      else resolve(message.result);
    } else if (message.method) {
      for (const listener of listeners) listener(message);
    }
  });

  const send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++nextId;
    pending.set(id, { resolve, reject });
    socket.send(JSON.stringify({ id, method, params }));
  });
  const waitFor = (method, timeout = 30_000) => new Promise((done) => {
    const timer = setTimeout(() => { listeners.delete(listener); done(null); }, timeout);
    const listener = (message) => {
      if (message.method === method) { clearTimeout(timer); listeners.delete(listener); done(message); }
    };
    listeners.add(listener);
  });
  const evaluate = async (expression) => {
    const result = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) {
      throw new Error(result.exceptionDetails.exception?.description ?? result.exceptionDetails.text);
    }
    return result.result.value;
  };
  const go = async (url) => {
    const loaded = waitFor("Page.loadEventFired");
    await send("Page.navigate", { url });
    await loaded;
  };
  const onEvent = (listener) => listeners.add(listener);

  await send("Page.enable");
  await send("Runtime.enable");

  const close = async () => {
    socket.close();
    chrome.kill();
    await sleep(500);
    try { rmSync(profile, { recursive: true, force: true }); } catch { /* Chrome may still hold files */ }
  };
  return { send, evaluate, go, waitFor, onEvent, close };
}
