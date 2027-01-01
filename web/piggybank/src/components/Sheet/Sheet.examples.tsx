import { useState } from "react";
import type { Example } from "#internal/examples";
import { Button } from "../Button/Button";
import { Form } from "../Form/Form";
import { List } from "../List/List";
import { Submit } from "../Submit/Submit";
import { Sheet, SheetPage } from "./Sheet";

function OpenSheet({ withBack = false }: { withBack?: boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button onPress={() => setOpen(true)}>Open sheet</Button>
      <Sheet
        title={withBack ? "Pick an icon" : "Delete account"}
        open={open}
        onClose={() => setOpen(false)}
        onBack={withBack ? () => {} : undefined}
      >
        {withBack ? (
          <SheetPage>
            <p>The sheet's first page.</p>
          </SheetPage>
        ) : (
          <p>The account and everything in it will be gone.</p>
        )}
      </Sheet>
    </>
  );
}

function TwoPages() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button onPress={() => setOpen(true)}>Open sheet</Button>
      <Sheet title="Add portfolio" open={open} onClose={() => setOpen(false)}>
        <SheetPage hidden>
          <p>The form's fields keep what was typed.</p>
        </SheetPage>
        <SheetPage>
          <p>The page that is shown.</p>
        </SheetPage>
      </Sheet>
    </>
  );
}

/** More rows than fit: only they scroll, the title and Save stay in view, and the page behind stays still. */
function LongForm() {
  const [open, setOpen] = useState(false);
  const rows = Array.from({ length: 16 }, (_, i) => ({
    id: String(i),
    title: `Portfolio ${i + 1}`,
  }));
  return (
    <>
      <Button onPress={() => setOpen(true)}>Open sheet</Button>
      <Sheet title="Long form" open={open} onClose={() => setOpen(false)}>
        <Form onSubmit={() => setOpen(false)}>
          <List items={rows} />
          <Submit pending={false}>Save</Submit>
        </Form>
      </Sheet>
    </>
  );
}

export const examples: Example[] = [
  {
    name: "Open",
    render: () => <OpenSheet />,
  },
  {
    name: "With a back button",
    render: () => <OpenSheet withBack />,
  },
  {
    name: "A page kept while another shows",
    render: () => <TwoPages />,
  },
  {
    name: "Longer than the screen, with a form",
    render: () => <LongForm />,
  },
];
