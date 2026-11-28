import Link from "next/link";
import type { ReactNode } from "react";
import styles from "./site.module.css";

export function Logo() {
  return (
    <Link href="/" className={styles.logo} aria-label="rea anything 首页">
      rea
      <span className={styles.logoDot} aria-hidden="true" />
    </Link>
  );
}

export function Header({ width, children }: { width: number; children?: ReactNode }) {
  return (
    <header className={styles.header} style={{ maxWidth: width }}>
      <Logo />
      {children}
    </header>
  );
}

export function Footer({ width, children }: { width: number; children: ReactNode }) {
  return (
    <footer className={styles.footer} style={{ maxWidth: width }}>
      {children}
    </footer>
  );
}

export { styles as siteStyles };
