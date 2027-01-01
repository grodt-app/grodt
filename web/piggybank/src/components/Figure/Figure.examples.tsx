import type { Example } from "#internal/examples";
import { Figure } from "./Figure";

const directionLabels = { up: "Gain", down: "Loss", flat: "No change" };

export const examples: Example[] = [
  {
    name: "Up",
    render: () => (
      <Figure
        figure={{ text: "+€1,234.56", direction: "up" }}
        directionLabels={directionLabels}
      />
    ),
  },
  {
    name: "Down",
    render: () => (
      <Figure
        figure={{ text: "−€234.56", direction: "down" }}
        directionLabels={directionLabels}
      />
    ),
  },
  {
    name: "Flat",
    render: () => (
      <Figure
        figure={{ text: "€0.00", direction: "flat" }}
        directionLabels={directionLabels}
      />
    ),
  },
  {
    name: "Small",
    render: () => (
      <Figure
        figure={{ text: "+11.1%", direction: "up" }}
        size="small"
        directionLabels={directionLabels}
      />
    ),
  },
  {
    // The labels PluginView gives a plugin's Figure, which no node carries.
    name: "Plugin",
    render: () => (
      <Figure
        figure={{ text: "+€1,234.56", direction: "up" }}
        directionLabels={{ up: "Up", down: "Down", flat: "Unchanged" }}
      />
    ),
  },
];
