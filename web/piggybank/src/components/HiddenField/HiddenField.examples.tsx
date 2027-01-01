import type { Example } from "#internal/examples";
import { HiddenField } from "./HiddenField";

export const examples: Example[] = [
  {
    name: "A chosen id the form sends",
    render: () => <HiddenField name="instrumentId" value="abc" />,
  },
];
