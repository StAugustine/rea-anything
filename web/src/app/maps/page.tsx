import type { Metadata } from "next";
import Link from "next/link";
import { MapGrid } from "@/components/MapGrid";
import { Footer, Header, siteStyles } from "@/components/Site";
import { apiQuery, maxSearchLength, pageLink, platformGroups, readMapSearch } from "@/lib/formats";
import { searchPublic } from "@/lib/server-api";
import styles from "../home.module.css";

export const metadata: Metadata = { title: "公开地图" };
export const dynamic = "force-dynamic";

const pageSize = 24;

export default async function MapsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const search = readMapSearch(await searchParams);
  const { jobs, next, failed } = await searchPublic(apiQuery(search, pageSize));
  const filtered = search.q !== "" || search.platform !== "";
  return (
    <div className={styles.page}>
      <Header width={1240}>
        <nav className={siteStyles.nav} aria-label="主导航">
          <Link className={siteStyles.navLink} href="/">上传</Link>
          <Link className={siteStyles.navLink} href="/mine">我的地图</Link>
        </nav>
      </Header>
      <section className={styles.section}>
        <div className={styles.sectionHead}>
          <h1 className={styles.sectionTitle}>公开地图</h1>
        </div>
        <form className={styles.search} action="/maps" method="get" role="search">
          <label className={styles.searchField}>
            <span className={styles.searchLabel}>应用名或包名</span>
            <input type="search" name="q" defaultValue={search.q} maxLength={maxSearchLength} placeholder="例如 level 或 org.example" autoComplete="off" />
          </label>
          <label className={styles.searchField}>
            <span className={styles.searchLabel}>平台</span>
            <select name="platform" defaultValue={search.platform}>
              <option value="">全部</option>
              {platformGroups.map((group) => (
                <option key={group.id} value={group.id}>
                  {group.name}
                </option>
              ))}
            </select>
          </label>
          <button type="submit" className={siteStyles.buttonDark}>
            搜索
          </button>
          {filtered ? <Link href="/maps">清除条件</Link> : null}
        </form>
        {failed ? <p className={styles.empty}>暂时取不到公开地图，请稍后再试。</p> : null}
        {!failed && jobs.length === 0 ? (
          <p className={styles.empty}>{filtered ? "没有符合条件的公开地图。换一个词，或者清除条件看看全部。" : "还没有人公开地图。"}</p>
        ) : null}
        {jobs.length > 0 ? <MapGrid items={jobs} /> : null}
        <div className={styles.pager}>
          {search.after ? <Link href={pageLink(search, "")}>回到最新</Link> : null}
          {next ? <Link href={pageLink(search, next)}>更早的 →</Link> : null}
        </div>
      </section>
      <Footer width={1240}>
        <span className={siteStyles.footerText}>rea anything · 仅供学习与安全研究参考</span>
        <Link href="/terms">使用条款</Link>
      </Footer>
    </div>
  );
}
