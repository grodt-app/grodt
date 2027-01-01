import { type ReactNode, useEffect, useRef } from "react";
import { useLabels } from "#internal/context";
import { useLinkClick } from "#internal/navigate";
import { Heading } from "../Heading/Heading";
import { Icon } from "../Icon/Icon";
import { Menu, type MenuItem } from "../Menu/Menu";
import { Text } from "../Text/Text";
import { VisuallyHidden } from "../VisuallyHidden/VisuallyHidden";
import styles from "./PageHeader.module.css";

/** One screen above this one in its trail. */
export type Crumb =
  | { label: string; to: string }
  | { label: string; onPress: () => void };

export type PageHeaderProps = {
  title: string;
  line?: string;
  avatar?: ReactNode;
  chip?: ReactNode;
  menu?: MenuItem[];
  action?: ReactNode;
  titleHidden?: boolean;
  trail?: Crumb[];
};

function CrumbLink({ label, chevron, ...crumb }: Crumb & { chevron: boolean }) {
  if ("onPress" in crumb)
    return (
      <button type="button" onClick={crumb.onPress}>
        {chevron && <Icon name="chevron-left" />}
        {label}
      </button>
    );
  return <CrumbAnchor label={label} to={crumb.to} chevron={chevron} />;
}

function CrumbAnchor({
  label,
  to,
  chevron,
}: {
  label: string;
  to: string;
  chevron: boolean;
}) {
  const onClick = useLinkClick(to);
  return (
    <a href={to} onClick={onClick}>
      {chevron && <Icon name="chevron-left" />}
      {label}
    </a>
  );
}

function PhoneBack({ parent, label }: { parent: Crumb; label: string }) {
  if ("onPress" in parent)
    return (
      <button
        type="button"
        className={styles.phoneBack}
        aria-label={label}
        onClick={parent.onPress}
      >
        <Icon name="chevron-left" />
        <span>{parent.label}</span>
      </button>
    );
  return <PhoneBackLink parent={parent} label={label} />;
}

function PhoneBackLink({
  parent,
  label,
}: {
  parent: { label: string; to: string };
  label: string;
}) {
  const onClick = useLinkClick(parent.to);
  return (
    <a
      className={styles.phoneBack}
      href={parent.to}
      aria-label={label}
      onClick={onClick}
    >
      <Icon name="chevron-left" />
      <span>{parent.label}</span>
    </a>
  );
}

/**
 * A detail screen's header: with a trail, a bar of back and its actions over the avatar, the title and a muted line;
 * without one, one row of the avatar, the title and the chip, one action, and a "more" menu of actions when it has
 * any. A hidden title keeps the level-1 heading for a screen reader only, with nothing else, for a screen whose hero
 * is its heading.
 */
export function PageHeader({
  title,
  line,
  avatar,
  chip,
  menu,
  action,
  titleHidden = false,
  trail,
}: PageHeaderProps) {
  const labels = useLabels();
  const showTrail = trail !== undefined && trail.length > 0;
  const sentinelRef = useRef<HTMLDivElement>(null);
  const barRef = useRef<HTMLDivElement>(null);
  const titleWrapperRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!showTrail || typeof IntersectionObserver === "undefined") return;
    const sentinel = sentinelRef.current;
    const bar = barRef.current;
    const titleWrapper = titleWrapperRef.current;
    if (!sentinel || !bar || !titleWrapper) return;
    const sentinelObserver = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) delete bar.dataset.scrolled;
        else if (entry.boundingClientRect.top < 0)
          bar.dataset.scrolled = "true";
      },
      { threshold: 0 },
    );
    const titleObserver = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) delete bar.dataset.titleInBar;
        else if (entry.boundingClientRect.top < 0)
          bar.dataset.titleInBar = "true";
      },
      { threshold: 0, rootMargin: "-44px 0px 0px 0px" },
    );
    sentinelObserver.observe(sentinel);
    titleObserver.observe(titleWrapper);
    return () => {
      sentinelObserver.disconnect();
      titleObserver.disconnect();
    };
  }, [showTrail]);

  if (titleHidden) {
    return (
      <Heading level={1}>
        <VisuallyHidden>{title}</VisuallyHidden>
      </Heading>
    );
  }
  const parent = showTrail ? trail[trail.length - 1] : undefined;
  return (
    <header
      className={styles.root}
      data-layout={showTrail ? "stacked" : undefined}
      data-trail={showTrail ? "true" : undefined}
    >
      {showTrail && parent ? (
        <>
          <div
            ref={sentinelRef}
            className={styles.sentinel}
            aria-hidden="true"
          />
          <div ref={barRef} className={styles.bar}>
            <nav aria-label={labels.breadcrumb} className={styles.crumbs}>
              <ol>
                {trail.map((crumb) => (
                  <li key={"to" in crumb ? crumb.to : crumb.label}>
                    <CrumbLink {...crumb} chevron={trail.length === 1} />
                  </li>
                ))}
              </ol>
            </nav>
            <PhoneBack parent={parent} label={labels.backTo(parent.label)} />
            <span className={styles.barTitle} aria-hidden="true">
              {title}
            </span>
            <div className={styles.barEnd}>
              {action}
              {menu && menu.length > 0 && <Menu items={menu} />}
            </div>
          </div>
        </>
      ) : null}
      <div className={styles.identity}>
        {avatar}
        <div className={styles.identityText}>
          <div ref={titleWrapperRef} className={styles.identityLine}>
            <Heading level={1} truncate>
              {title}
            </Heading>
            {chip}
          </div>
          {line !== undefined && (
            <Text variant="label" tone="muted">
              {line}
            </Text>
          )}
        </div>
      </div>
      {!showTrail && action}
      {!showTrail && menu && menu.length > 0 && <Menu items={menu} />}
    </header>
  );
}
