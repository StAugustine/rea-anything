import type { Metadata } from "next";
import Link from "next/link";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import styles from "./not-found.module.css";

export const metadata: Metadata = { title: "没有这个页面", robots: { index: false } };

export default function NotFound() {
  return (
    <div className={styles.page}>
      <Header>
        <SiteNav />
      </Header>
      <main className={styles.main}>
        <span className={styles.code}>404</span>
        <h1 className={styles.title}>没有这个页面。</h1>
        <p className={styles.text}>地址可能写错了；也可能它是一张私有的地图、已经被删除，或者因举报被下架。私有的地图只有上传它的那台设备能打开。</p>
        <div className={styles.actions}>
          <Link className={styles.primary} href="/">
            回首页
          </Link>
          <Link className={styles.secondary} href="/maps">
            看公开地图
          </Link>
          <Link className={styles.secondary} href="/mine">
            我的地图
          </Link>
        </div>
      </main>
      <SiteFooter />
    </div>
  );
}
