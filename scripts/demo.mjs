import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");
const serverDir = path.join(repoRoot, "server");
const serverEnvPath = path.join(serverDir, ".env");
const isWin = process.platform === "win32";

if (!fs.existsSync(serverEnvPath)) {
  console.error(
    `Missing ${serverEnvPath}. Copy server/.env.example to server/.env and fill in your values.`,
  );
  process.exit(1);
}

// Forward only PORT and VITE_* values from server/.env into the frontend process
// so Vite works without a root .env (never leaking server-only secrets).
let apiPort = "8081";
const webEnv = { ...process.env };
const content = fs.readFileSync(serverEnvPath, "utf8").replace(/^\uFEFF/, "");

for (const rawLine of content.split(/\r?\n/)) {
  const line = rawLine.trim();
  if (!line || line.startsWith("#")) continue;
  const eq = line.indexOf("=");
  if (eq === -1) continue;
  const key = line.slice(0, eq).trim();
  const val = line
    .slice(eq + 1)
    .trim()
    .replace(/^["']|["']$/g, "");
  if (key === "PORT" && val) {
    apiPort = val;
  } else if (key.startsWith("VITE_") && val && !webEnv[key]) {
    webEnv[key] = val;
  }
}

if (!webEnv.VITE_API_URL) {
  webEnv.VITE_API_URL = `http://localhost:${apiPort}`;
}

console.log("");
console.log("Starting Lorebook local demo...");
console.log("  Frontend : http://localhost:8080");
console.log(`  Go API   : http://localhost:${apiPort}/healthz`);
console.log("  Press Ctrl+C to stop both services.");
console.log("");

let shuttingDown = false;
const children = [];

function killTree(child) {
  if (!child || child.exitCode !== null || child.killed) return;
  if (isWin) {
    spawn("taskkill", ["/PID", String(child.pid), "/T", "/F"], { stdio: "ignore" });
  } else {
    try {
      process.kill(-child.pid, "SIGTERM");
    } catch {
      child.kill("SIGTERM");
    }
  }
}

function shutdown(code = 0) {
  if (shuttingDown) return;
  shuttingDown = true;
  console.log("\nStopping Lorebook local services...");
  for (const child of children) killTree(child);
  setTimeout(() => process.exit(code), 300);
}

const serverProc = isWin
  ? spawn("go run ./cmd/server", { cwd: serverDir, stdio: "inherit", shell: true })
  : spawn("go", ["run", "./cmd/server"], { cwd: serverDir, stdio: "inherit", detached: true });

const webProc = isWin
  ? spawn("pnpm run dev", { cwd: repoRoot, env: webEnv, stdio: "inherit", shell: true })
  : spawn("pnpm", ["run", "dev"], { cwd: repoRoot, env: webEnv, stdio: "inherit", detached: true });

children.push(serverProc, webProc);

serverProc.on("exit", (code) => {
  if (!shuttingDown) {
    console.error(`Go server exited with code ${code ?? 1}.`);
    shutdown(code ?? 1);
  }
});

webProc.on("exit", (code) => {
  if (!shuttingDown) {
    console.error(`Frontend dev server exited with code ${code ?? 1}.`);
    shutdown(code ?? 1);
  }
});

process.on("SIGINT", () => shutdown(0));
process.on("SIGTERM", () => shutdown(0));
