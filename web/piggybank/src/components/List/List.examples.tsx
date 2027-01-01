import { useState } from "react";
import type { Example } from "#internal/examples";
import { Avatar } from "../Avatar/Avatar";
import { Badge } from "../Badge/Badge";
import { IconButton } from "../IconButton/IconButton";
import { Inline } from "../Inline/Inline";
import { List } from "./List";

/** Rows that move up and down: each slides to its new place, the one moved lifted over the others. */
function Reorder() {
  const [order, setOrder] = useState([
    "Pension",
    "Brokerage",
    "Emergency fund",
    "House deposit",
  ]);
  const [moved, setMoved] = useState<string>();
  const move = (i: number, j: number) => {
    const next = [...order];
    [next[i], next[j]] = [next[j], next[i]];
    setOrder(next);
    setMoved(order[i]);
  };
  return (
    <List
      lifted={moved}
      items={order.map((name, i) => ({
        id: name,
        title: name,
        avatar: <Avatar name={name} />,
        actions: (
          <Inline gap="xs">
            <IconButton
              icon="chevron-up"
              label={`Move ${name} up`}
              disabled={i === 0}
              onPress={() => move(i, i - 1)}
            />
            <IconButton
              icon="chevron-down"
              label={`Move ${name} down`}
              disabled={i === order.length - 1}
              onPress={() => move(i, i + 1)}
            />
          </Inline>
        ),
      }))}
    />
  );
}

export const examples: Example[] = [
  {
    name: "Link",
    render: () => (
      <List
        items={[
          {
            id: "erste",
            title: "Erste Bank",
            detail: "Brokerage",
            badge: <Badge>Stale</Badge>,
            value: "€ 12,400.00",
            avatar: <Avatar name="Erste Bank" />,
            to: "/brokerage/erste",
          },
        ]}
      />
    ),
  },
  {
    name: "Press",
    render: () => (
      <List items={[{ id: "refresh", title: "Refresh", onPress: () => {} }]} />
    ),
  },
  {
    name: "Press, named for a screen reader",
    render: () => (
      <List
        items={[
          {
            id: "vwce",
            title: "VWCE · XETR",
            detail: "EUR · You hold 2",
            badge: <Badge>Held</Badge>,
            label: "Choose VWCE · XETR · EUR",
            onPress: () => {},
          },
        ]}
      />
    ),
  },
  {
    name: "Press, disabled",
    render: () => (
      <List
        items={[
          {
            id: "refresh",
            title: "Refresh",
            onPress: () => {},
            disabled: true,
          },
        ]}
      />
    ),
  },
  {
    name: "Action",
    render: () => (
      <List
        items={[
          {
            id: "backup",
            title: "Backups",
            detail: "Last one failed",
            action: { label: "Back up", onPress: () => {} },
          },
        ]}
      />
    ),
  },
  {
    name: "Plain",
    render: () => (
      <List items={[{ id: "plain", title: "Excluded", note: "Not counted" }]} />
    ),
  },
  {
    name: "Wrap",
    render: () => (
      <List
        items={[
          {
            id: "wrap",
            title: "Note",
            value:
              "A note long enough that the row wraps it onto more than one line.",
            wrap: true,
          },
        ]}
      />
    ),
  },
  {
    name: "Muted",
    render: () => (
      <List
        items={[
          {
            id: "muted",
            title: "Partial: no value for Erste Bank yet.",
            muted: true,
          },
        ]}
      />
    ),
  },
  {
    name: "Extra actions",
    render: () => (
      <List
        items={[
          {
            id: "first-market",
            title: "1. First Market",
            detail: "first-market",
            actions: (
              <Inline gap="xs">
                <IconButton icon="chevron-up" label="Move First Market up" />
                <IconButton
                  icon="chevron-down"
                  label="Move First Market down"
                />
              </Inline>
            ),
          },
        ]}
      />
    ),
  },
  {
    name: "Reorder: rows slide, the moved one lifted",
    render: () => <Reorder />,
  },
  {
    name: "See all",
    render: () => (
      <List
        items={[
          { id: "row-1", title: "Row 1" },
          { id: "row-2", title: "Row 2" },
          { id: "row-3", title: "Row 3" },
        ]}
        cap={2}
        seeAll="/transactions"
      />
    ),
  },
  {
    name: "Capped, with a tail row",
    render: () => (
      <List
        items={[
          { id: "row-1", title: "Row 1" },
          { id: "row-2", title: "Row 2" },
          { id: "row-3", title: "Row 3" },
        ]}
        cap={2}
        seeAll="/transactions"
        tail={[{ id: "tail", title: "Add a transaction", to: "/transactions" }]}
      />
    ),
  },
  {
    name: "Error",
    render: () => (
      <List
        items={[
          {
            id: "error",
            title: "Erste Bank",
            detail: "Brokerage",
            error: "The last sync failed.",
          },
        ]}
      />
    ),
  },
];
