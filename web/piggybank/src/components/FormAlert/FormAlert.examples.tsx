import type { Example } from "#internal/examples";
import { FormAlert } from "./FormAlert";

export const examples: Example[] = [
  {
    name: "Alert",
    render: () => <FormAlert message="That name is taken." />,
  },
];
