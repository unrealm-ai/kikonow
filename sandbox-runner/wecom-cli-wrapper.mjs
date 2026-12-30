import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const native = "/opt/kikonow/bin/wecom-cli-native";

const helpFlags = new Set(["--help", "-h"]);
const versionFlags = new Set(["--version", "-V"]);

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
    "WECOM_CLI_BASE_URL",
    "WECOM_CLI_AUTH_ENDPOINT",
    "WECOM_CLI_ADDITIONAL_HEADERS",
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
    if (!version && !(topHelp && !env.KIKO_WECOM_CLI_GRANT)) {
      const port = Number(env.KIKO_WECOM_RUNNER_PORT);
      const grant = env.KIKO_WECOM_CLI_GRANT;
      if (!Number.isInteger(port) || port < 1 || port > 65535 || !grant) {
        console.error(
          "WeCom CLI is not authorized for the current employee and turn.",
        );
        return 2;
      }
      childEnv.WECOM_CLI_BASE_URL = "http://127.0.0.1:" + port + "/wecom-cli";
      childEnv.WECOM_CLI_AUTH_ENDPOINT = childEnv.WECOM_CLI_BASE_URL + "/auth/disabled";
      // Synthetic signed KIKO execution grant. The real provider token
      // lives only in Backend, never in the native CLI process.
      childEnv.WECOM_CLI_ACCESS_TOKEN = grant;
    }
    const result = execute(native, args, { env: childEnv, stdio: "inherit" });
    return result.status ?? 1;
  } catch {
    console.error("WeCom CLI could not start.");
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
