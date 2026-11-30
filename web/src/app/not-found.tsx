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
        <h1 className={styles.title}>页面不存在</h1>
        <p className={styles.text}>链接可能有误，或该地图尚未完成、已删除、已下架。未完成的分析仅限上传设备访问。</p>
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
