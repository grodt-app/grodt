import {
  type AvatarIcon,
  defaultIcon,
  iconPaths,
} from "#internal/avatar-icons";
import styles from "./Avatar.module.css";

export type AvatarProps =
  | { name: string; size?: "mini" | "default" | "medium" | "large" }
  | {
      icon: AvatarIcon | null;
      size?: "mini" | "default" | "medium" | "large";
      tone?: "solid" | "soft";
    }
  | { empty: true; size?: "mini" | "default" | "medium" | "large" };

// The fixed palette of avatars: one lightness and chroma, so white initials read on each in both themes.
const palette = [25, 60, 145, 185, 230, 270, 310, 350].map(
  (hue) => `oklch(0.5 0.12 ${hue})`,
);

/** The initials of name (the first letters of its first two words) and its colour, the same for the same name. */
export function avatarOf(name: string): { initials: string; colour: string } {
  let hash = 0;
  for (const ch of name) hash = (hash * 31 + (ch.codePointAt(0) ?? 0)) >>> 0;
  const initials = name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => [...word][0])
    .join("")
    .toUpperCase();
  return { initials, colour: palette[hash % palette.length] };
}

/**
 * A circle: a portfolio's icon (or the default) on ink, or on the track when soft, given icon; otherwise name's
 * initials on name's colour, as for a brokerage. Decorative: the name is always shown beside it.
 */
export function Avatar(props: AvatarProps) {
  const size = props.size ?? "default";
  if ("empty" in props) {
    return (
      <span
        className={styles.root}
        data-kind="empty"
        data-size={size}
        aria-hidden="true"
      />
    );
  }
  if ("icon" in props) {
    return (
      <span
        className={styles.root}
        data-kind="portfolio"
        data-size={size}
        data-tone={props.tone === "soft" ? "soft" : undefined}
        aria-hidden="true"
      >
        <svg className={styles.glyph} viewBox="0 0 24 24" aria-hidden="true">
          {(iconPaths[props.icon ?? defaultIcon] ?? iconPaths[defaultIcon]).map(
            (d) => (
              <path key={d} d={d} />
            ),
          )}
        </svg>
      </span>
    );
  }
  const { initials, colour } = avatarOf(props.name);
  return (
    <span
      className={styles.root}
      data-kind="name"
      data-size={size}
      style={{ background: colour }}
      aria-hidden="true"
    >
      {initials}
    </span>
  );
}
