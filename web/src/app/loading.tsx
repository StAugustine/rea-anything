import { Header, SiteNav } from "@/components/Site";
import styles from "./loading.module.css";

export default function Loading() {
  return (
    <div className={styles.page}>
      <Header>
        <SiteNav />
      </Header>
      <main className={styles.main} aria-busy="true" aria-label="正在加载">
        <span className={`${styles.line} ${styles.wide}`} />
        <span className={`${styles.line} ${styles.mid}`} />
        <span className={`${styles.line} ${styles.short}`} />
      </main>
    </div>
  );
}
