import type { Example } from "#internal/examples";
import { TextField } from "../TextField/TextField";
import { Reveal } from "./Reveal";

export const examples: Example[] = [
  {
    name: "A note",
    render: () => (
      <Reveal label="Add a note">
        <TextField name="note" label="Note" hint="Optional." />
      </Reveal>
    ),
  },
];
