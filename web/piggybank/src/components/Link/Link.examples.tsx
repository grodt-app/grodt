import type { Example } from "#internal/examples";
import { Inline } from "../Inline/Inline";
import { Text } from "../Text/Text";
import { Link } from "./Link";

export const examples: Example[] = [
  {
    name: "Default",
    render: () => (
      <Text>
        Read the <Link to="/settings">settings</Link>.
      </Text>
    ),
  },
  {
    name: "An address outside the app",
    render: () => (
      <Text>
        Grodt is on{" "}
        <Link external to="https://github.com/grodt-app/grodt">
          GitHub
        </Link>
        .
      </Text>
    ),
  },
  {
    name: "In a row",
    render: () => (
      <Inline gap="xs">
        <Link to="/settings">Settings</Link>
        <Link to="/plugins">Plugins</Link>
      </Inline>
    ),
  },
];
