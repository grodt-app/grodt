import { type ReactNode, useEffect } from "react";
import { useNavigate } from "#internal/context";
import { Icon, type IconName } from "../Icon/Icon";
import styles from "./AppShell.module.css";

export type AppShellTab = {
  to: string;
  label: string;
  icon: IconName;
  current: boolean;
};

export type AppShellProps = {
  navLabel: string;
  tabs: AppShellTab[];
  collapsed: boolean;
  onToggleCollapsed: () => void;
  collapseLabel: string;
  expandLabel: string;
  wide?: boolean;
  children: ReactNode;
};

/**
 * The frame of every screen: the navigation, a bottom bar on a phone and a sticky sidebar
 * on a wide screen, and the main column beside it. Wide widens the main column.
 */
export function AppShell({
  navLabel,
  tabs,
  collapsed,
  onToggleCollapsed,
  collapseLabel,
  expandLabel,
  wide = false,
  children,
}: AppShellProps) {
  const navigate = useNavigate();
  // `[` toggles the sidebar, unless the key is going into a field someone is typing in.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "[" || e.ctrlKey || e.metaKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      if (target?.closest?.("input, textarea, select, [contenteditable]"))
        return;
      onToggleCollapsed();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onToggleCollapsed]);
  return (
    <div className={styles.root} data-collapsed={collapsed}>
      <nav className={styles.nav} aria-label={navLabel}>
        <ul className={styles.tabs}>
          {tabs.map((tab) => (
            <li key={tab.to}>
              <a
                className={styles.tab}
                href={tab.to}
                aria-current={tab.current ? "page" : undefined}
                title={tab.label}
                onClick={(e) => {
                  // A modified or middle click keeps the browser's own behaviour, such as a new tab.
                  if (
                    e.button !== 0 ||
                    e.metaKey ||
                    e.ctrlKey ||
                    e.shiftKey ||
                    e.altKey
                  )
                    return;
                  e.preventDefault();
                  navigate(tab.to);
                }}
              >
                <Icon name={tab.icon} />
                <span className={styles.label}>{tab.label}</span>
              </a>
            </li>
          ))}
        </ul>
        <div className={styles.collapseWrap}>
          <button
            type="button"
            className={styles.collapse}
            onClick={onToggleCollapsed}
            aria-label={collapsed ? expandLabel : collapseLabel}
            aria-expanded={!collapsed}
          >
            <Icon name="panel" />
          </button>
          <span className={styles.collapseTip} aria-hidden="true">
            {collapsed ? expandLabel : collapseLabel}
          </span>
        </div>
      </nav>
      <main className={styles.main} data-wide={wide ? "true" : undefined}>
        {children}
      </main>
    </div>
  );
}
