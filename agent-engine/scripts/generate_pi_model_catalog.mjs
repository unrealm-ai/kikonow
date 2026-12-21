#!/usr/bin/env node
// Generates agent-engine/internal/pi/model_catalog.json from the locked
// @earendil-works/pi-ai built-in model registry. Only the three wire APIs
// supported by Kiko's Pi runtime and the thinking/compat metadata needed for
// models.json are extracted.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const engineRoot = resolve(here, "..");
const outPath = resolve(engineRoot, "internal/pi/model_catalog.json");
const piModelsPath = resolve(engineRoot, "node_modules/@earendil-works/pi-ai/dist/models.generated.js");

const SUPPORTED_APIS = new Set([
  "openai-completions",
  "openai-responses",
  "anthropic-messages",
]);

function sortKeys(value) {
  if (Array.isArray(value)) {
    return value.map(sortKeys);
  }
  if (value !== null && typeof value === "object") {
    const sorted = {};
    for (const key of Object.keys(value).sort()) {
      sorted[key] = sortKeys(value[key]);
    }
    return sorted;
  }
  return value;
}

const { MODELS } = await import(piModelsPath);

const groups = new Map();
for (const provider of Object.keys(MODELS).sort()) {
  const models = MODELS[provider];
  for (const key of Object.keys(models).sort()) {
    const model = models[key];
    if (!SUPPORTED_APIS.has(model.api)) continue;
    const baseUrl = model.baseUrl ?? "";
    const groupKey = `${provider}\0${model.api}\0${baseUrl}`;
    let group = groups.get(groupKey);
    if (!group) {
      group = { provider, api: model.api, baseUrl, models: [] };
      groups.set(groupKey, group);
    }
    const entry = {
      id: model.id,
      reasoning: Boolean(model.reasoning),
    };
    if (model.thinkingLevelMap && Object.keys(model.thinkingLevelMap).length > 0) {
      entry.thinkingLevelMap = sortKeys(model.thinkingLevelMap);
    }
    if (model.compat && Object.keys(model.compat).length > 0) {
      entry.compat = sortKeys(model.compat);
    }
    group.models.push(entry);
  }
}

const providers = [...groups.values()].sort((a, b) =>
  a.provider.localeCompare(b.provider)
  || a.api.localeCompare(b.api)
  || a.baseUrl.localeCompare(b.baseUrl),
);
for (const group of providers) {
  group.models.sort((a, b) => a.id.localeCompare(b.id));
}

const lines = ['{"providers":['];
providers.forEach((group, groupIndex) => {
  const groupSuffix = groupIndex < providers.length - 1 ? "," : "";
  lines.push(
    `  {"provider":${JSON.stringify(group.provider)},"api":${JSON.stringify(group.api)},"baseUrl":${JSON.stringify(group.baseUrl)},"models":[`,
  );
  group.models.forEach((model, modelIndex) => {
    const modelSuffix = modelIndex < group.models.length - 1 ? "," : "";
    lines.push(`    ${JSON.stringify(model)}${modelSuffix}`);
  });
  lines.push(`  ]}${groupSuffix}`);
});
lines.push("]}");
const content = lines.join("\n") + "\n";

if (process.argv.includes("--check")) {
  let existing = "";
  try {
    existing = readFileSync(outPath, "utf8");
  } catch {
    console.error(`Missing ${outPath}; run: node scripts/generate_pi_model_catalog.mjs`);
    process.exit(1);
  }
  if (existing !== content) {
    console.error(`${outPath} is out of date with @earendil-works/pi-ai; run: node scripts/generate_pi_model_catalog.mjs`);
    process.exit(1);
  }
  process.exit(0);
}

writeFileSync(outPath, content, "utf8");
console.log(`Wrote ${outPath} (${providers.length} provider groups, ${providers.reduce((sum, g) => sum + g.models.length, 0)} models, ${content.length} bytes)`);
