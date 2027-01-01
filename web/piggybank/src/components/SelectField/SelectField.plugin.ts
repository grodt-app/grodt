import { definePlugin, type PluginSpec } from "#internal/plugin-spec";
import type { SelectFieldProps } from "./SelectField";

export const plugins: PluginSpec[] = [
  definePlugin<SelectFieldProps>("SelectField", {
    field: "select",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      options: { kind: "options", required: true },
      hint: { kind: "words" },
      required: { kind: "bool" },
      defaultValue: { kind: "string" },
    },
  }),
  definePlugin<SelectFieldProps>("AccountField", {
    field: "account",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      required: { kind: "bool" },
      defaultValue: { kind: "string" },
    },
  }),
  definePlugin<SelectFieldProps>("PortfolioField", {
    field: "portfolio",
    props: {
      name: { kind: "string", required: true },
      label: { kind: "words", required: true },
      required: { kind: "bool" },
      defaultValue: { kind: "string" },
    },
  }),
];
