import type { ReactNode } from "react";

// What a component's `<Name>.examples.tsx` exports, as `export const examples: Example[]`, for the catalogue.
export type Example = { name: string; render: () => ReactNode };
