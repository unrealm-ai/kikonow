import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const native = "/opt/kikoteam/bin/wecom-cli-native";

// Deny known chat-history/query forms, not the entire messaging service.
// Business commands and their payloads are not matched as shell text.
const history = new Set([
  "message",
  "messages",
  "history",
  "message-history",
  "message_history",
]);
const reads = new Set([
  "search",
  "list",
  "get",
  "fetch",
  "read",
  "search-messages",
  "search_messages",
]);
const helpFlags = new Set(["--help", "-h"]);
const versionFlags = new Set(["--version", "-V"]);
const takesValue = new Set(["--log-level", "--lang", "--header"]);

export function blocksWecomMessageQuery(args) {
  const command = [];
  for (let i = 0; i < args.length && command.length < 3; i++) {
    const part = args[i];
    if (part === "--") break;
    if (takesValue.has(part)) {
      i++;
      continue;
    }
    if (part.startsWith("-")) continue;
    command.push(part.toLowerCase());
  }
  const [service, resource, op] = command;
  if (service === "chat")
    return (
      history.has(resource) ||
      resource === "search-messages" ||
      resource === "search_messages"
    );
  if (service !== "message" && service !== "msg") return false;
  return (
    history.has(resource) ||
    reads.has(resource) ||
    (resource === "aibot" && (history.has(op) || reads.has(op)))
  );
}

export async function runWecomCLI(
  args,
  env = process.env,
  request = fetch,
  execute = spawnSync,
) {
  const childEnv = { ...env };
  for (const key of [
    "WECOM_CLI_ACCESS_TOKEN",
    "WECOM_CLI_CONFIG_DIR",
    "KIKO_WECOM_RUNNER_PORT",
    "KIKO_WECOM_CLI_GRANT",
  ])
    delete childEnv[key];
  const config = mkdtempSync(join(tmpdir(), "kiko-wecom-cli-"));
  childEnv.WECOM_CLI_CONFIG_DIR = config;
  try {
    const version = args.length === 1 && versionFlags.has(args[0]);
    const topHelp =
      args.length === 0 || (args.length === 1 && helpFlags.has(args[0]));
    const help =
      helpFlags.has(args.at(-1)) &&
      args
        .slice(0, -1)
        .every(
          (word) => /^[a-zA-Z0-9_+-]+$/.test(word) && !word.startsWith("-"),
        );
    if (!version && !(topHelp && !env.KIKO_WECOM_CLI_GRANT)) {
      const port = Number(env.KIKO_WECOM_RUNNER_PORT);
      const grant = env.KIKO_WECOM_CLI_GRANT;
      if (!Number.isInteger(port) || port < 1 || port > 65535 || !grant) {
        console.error(
          "WeCom CLI is not authorized for the current employee and turn.",
        );
        return 2;
      }
      if (!help && blocksWecomMessageQuery(args)) {
        console.error(
          "Chat message queries use the authorized conversation tools, not WeCom CLI.",
        );
        return 2;
      }
      const res = await request(
        "http://127.0.0.1:" + port + "/wecom-cli/token",
        {
          method: "POST",
          headers: { authorization: "Bearer " + grant },
          redirect: "error",
          signal: AbortSignal.timeout(15_000),
        },
      );
      if (!res.ok) throw new Error("token request failed");
      const value = await res.json();
      if (typeof value.token !== "string" || !value.token)
        throw new Error("token unavailable");
      childEnv.WECOM_CLI_ACCESS_TOKEN = value.token;
    }
    const result = execute(native, args, { env: childEnv, stdio: "inherit" });
    return result.status ?? 1;
  } catch {
    console.error("WeCom CLI could not get a robot token or start.");
    return 1;
  } finally {
    rmSync(config, { recursive: true, force: true });
  }
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  process.exitCode = await runWecomCLI(process.argv.slice(2));
}
