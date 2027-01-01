import type { PluginSpec } from "./internal/plugin-spec";

const modules = import.meta.glob<{ plugins: PluginSpec[] }>(
  "./components/*/*.plugin.ts",
  { eager: true },
);

export const pluginSpecs: Record<string, PluginSpec> = {};
for (const mod of Object.values(modules)) {
  for (const spec of mod.plugins) {
    pluginSpecs[spec.component] = spec;
  }
}
