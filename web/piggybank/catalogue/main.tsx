import { useState } from "react";
import { createRoot } from "react-dom/client";
import type { Example } from "#internal/examples";
import {
  Badge,
  Button,
  Card,
  CodeBox,
  goOf,
  Heading,
  Inline,
  type PiggyBankLabels,
  PiggyBankProvider,
  pluginSpecs,
  Section,
  Stack,
  Text,
} from "../src/index";
import styles from "./catalogue.module.css";

/** Every component's examples, keyed by its file's path. */
const modules = import.meta.glob<{ examples: Example[] }>(
  "../src/components/*/*.examples.tsx",
  { eager: true },
);

/** Each component's folder name and its examples, sorted by name. */
const components = Object.entries(modules)
  .map(([path, module]) => ({
    name: path.split("/").at(-2) ?? path,
    examples: module.examples,
  }))
  .sort((a, b) => a.name.localeCompare(b.name));

const themes = ["Auto", "Light", "Dark"] as const;
type Theme = (typeof themes)[number];

/** The same English labels the app's screens show. */
const labels: PiggyBankLabels = {
  back: "Back",
  backTo: (name) => `Back to ${name}`,
  breadcrumb: "Breadcrumb",
  close: "Close",
  more: "More",
  loading: "Loading",
  error: "This could not be loaded just now.",
  retry: "Retry",
  seeAll: "See all",
};

const navigate = (to: string) => console.log("navigate", to);

function Catalogue() {
  const [theme, setTheme] = useState<Theme>("Auto");
  const choose = (next: Theme) => {
    setTheme(next);
    if (next === "Auto") delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = next.toLowerCase();
  };
  return (
    <main className={styles.page}>
      <Stack gap="base">
        <Stack gap="sm">
          <Heading level={1}>PiggyBank</Heading>
          <Inline gap="sm" wrap>
            {themes.map((name) => (
              <Button
                key={name}
                variant={theme === name ? "action" : "secondary"}
                onPress={() => choose(name)}
              >
                {name}
              </Button>
            ))}
          </Inline>
        </Stack>
        <nav aria-label="Components">
          <Inline gap="sm" wrap>
            {components.map((component) => (
              <a
                key={component.name}
                className={styles.link}
                href={`#${component.name}`}
              >
                {component.name}
              </a>
            ))}
          </Inline>
        </nav>
        {components.length === 0 ? (
          <Text>No components yet.</Text>
        ) : (
          components.map((component) => {
            const spec = pluginSpecs[component.name];
            return (
              <div key={component.name} id={component.name}>
                <Section
                  title={component.name}
                  framed={false}
                  actions={spec ? <Badge>Open to plugins</Badge> : undefined}
                >
                  <div className={styles.grid}>
                    {component.examples.map((example) => (
                      <div
                        key={example.name}
                        className={styles.frame}
                        data-preview={
                          component.name === "AuthPage" ? "full" : undefined
                        }
                      >
                        <Card padded>
                          <Stack gap="sm">
                            <Text variant="label" tone="muted">
                              {example.name}
                            </Text>
                            {example.render()}
                          </Stack>
                        </Card>
                      </div>
                    ))}
                  </div>
                  {spec?.example && (
                    <CodeBox
                      label="Go"
                      text={goOf(spec.example.node, pluginSpecs)}
                      copyLabel="Copy"
                      copiedLabel="Copied"
                      copyFailedLabel="Could not copy"
                    />
                  )}
                </Section>
              </div>
            );
          })
        )}
      </Stack>
    </main>
  );
}

const root = document.getElementById("root");
if (!root) throw new Error("No #root element in index.html");
createRoot(root).render(
  <PiggyBankProvider navigate={navigate} labels={labels}>
    <Catalogue />
  </PiggyBankProvider>,
);
