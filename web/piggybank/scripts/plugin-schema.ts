import { readdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { icons } from "#internal/icons";
import { type PluginSpec, schemaOf } from "#internal/plugin-spec";

const out = process.argv[2];
if (out === undefined) {
  throw new Error("usage: plugin-schema.ts <out file>");
}

const components = join(import.meta.dirname, "..", "src", "components");
const folders = (await readdir(components, { withFileTypes: true }))
  .filter((entry) => entry.isDirectory())
  .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));

const specs: PluginSpec[] = [];
for (const folder of folders) {
  const dir = join(components, folder.name);
  const file = `${folder.name}.plugin.ts`;
  if (!(await readdir(dir)).includes(file)) {
    continue;
  }
  const mod = (await import(pathToFileURL(join(dir, file)).href)) as {
    plugins: PluginSpec[];
  };
  specs.push(...mod.plugins);
}

await writeFile(out, schemaOf(specs, Object.keys(icons)));
