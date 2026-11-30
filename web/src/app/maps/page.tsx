import type { Metadata } from "next";
import Link from "next/link";
import { OrbitMap } from "@/components/OrbitMap";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import { initialOf, platformOf } from "@/lib/format";
import { apiQuery, appPlatforms, appsQuery, conditions, facetQuery, isFiltered, mapsLink, maxSearchLength, pageLink, platformCounts, platformGroups, readMapSearch, toggled, type MapSearch } from "@/lib/formats";
import { isoDay } from "@/lib/report-gaps";
import { loadApps, loadFacets, searchPublic } from "@/lib/server-api";
import type { AppCard, Facets, Listing } from "@/lib/types";
import styles from "./gallery.module.css";

export const metadata: Metadata = { title: "公开地图" };
export const dynamic = "force-dynamic";

const pageSize = 24;

function Facet({ href, name, count, on }: { href: string; name: string; count?: number | undefined; on: boolean }) {
  const inside = (
    <>
      <span className={styles.facetName}>{name}</span>
      {count === undefined ? null : (
        <span className={styles.facetCount} aria-hidden="true">
          {count}
        </span>
      )}
    </>
  );
  const spoken = `${name}${count === undefined ? "" : `，${count} 次`}${on ? "，已选，点一下取消" : ""}`;
  if (count === 0 && !on) {
    return (
      <li>
        <span className={`${styles.facet} ${styles.facetOff}`} aria-label={`${name}，没有`}>
          {inside}
        </span>
      </li>
    );
  }
  return (
    <li>
      <Link className={styles.facet} href={href} aria-current={on ? "true" : undefined} aria-label={spoken}>
        {inside}
      </Link>
    </li>
  );
}

function shortFingerprint(signer: string | undefined): string {
  return signer && signer.length > 16 ? `${signer.slice(0, 8)}…${signer.slice(-8)}` : (signer ?? "");
}

function Filters({ search, facets }: { search: MapSearch; facets: Facets | undefined }) {
  const byApp = search.by === "app";
  const platforms = byApp
    ? platformGroups.filter((group) => appPlatforms.includes(group.id)).map((group) => ({ id: group.id, name: group.name, count: undefined }))
    : facets
      ? platformCounts(facets.kinds).filter((item) => item.count > 0 || item.id === search.platform)
      : platformGroups.map((group) => ({ id: group.id, name: group.name, count: undefined }));
  if (platforms.length === 0) return null;
  return (
    <aside className={styles.filters} aria-label="筛选">
      <section className={styles.facetGroup}>
        <h2 className={styles.facetTitle}>平台</h2>
        <ul className={styles.facetList}>
          {platforms.map((item) => (
            <Facet key={item.id} name={item.name} count={item.count} on={search.platform === item.id} href={mapsLink(search, { platform: search.platform === item.id ? "" : item.id })} />
          ))}
        </ul>
      </section>
      {byApp ? (
        <p className={styles.facetNote}>「按应用」仅收录可识别身份的 Android / iOS 安装包；按发现或可信度筛选请切换至「按分析」。</p>
      ) : (
        (["findings", "confidence"] as const).map((group) => (
          <section key={group} className={styles.facetGroup}>
            <h2 className={styles.facetTitle}>{group === "findings" ? "发现" : "可信度"}</h2>
            <ul className={styles.facetList}>
              {conditions
                .filter((condition) => condition.group === group)
                .map((condition) => (
                  <Facet key={condition.id} name={condition.name} count={facets?.has[condition.id]} on={search.has.includes(condition.id)} href={mapsLink(search, { has: toggled(search.has, condition.id) })} />
                ))}
            </ul>
          </section>
        ))
      )}
      {byApp ? null : <p className={styles.facetNote}>仅表示本次分析已检出，未检出不代表不存在。</p>}
    </aside>
  );
}

function Cards({ jobs }: { jobs: readonly Listing[] }) {
  return (
    <ul className={styles.cards}>
      {jobs.map((job) => {
        const name = job.app_name ?? "未命名应用";
        return (
          <li key={job.id}>
            <Link className={styles.card} href={`/jobs/${job.id}/report`}>
              <span className={styles.thumb} aria-hidden="true">
                <OrbitMap items={job.categories.map((category) => ({ category }))} initial={initialOf(name)} label="" whole />
              </span>
              <span className={styles.cardBody}>
                <span className={styles.cardHead}>
                  <span className={styles.cardName}>
                    {name}
                    {job.version ? <span className={styles.cardVersion}>{job.version}</span> : null}
                  </span>
                  <span className={styles.platformTag}>{platformOf(job.kind)}</span>
                </span>
                {job.headline ? <span className={styles.cardLine}>{job.headline}</span> : null}
                <span className={styles.cardMeta}>
                  <span>
                    {job.categories.length} 个发现
                    {job.inferred ? ` · ${job.inferred} 条推断` : ""} · {job.origins ?? 0} 处代码位置
                  </span>
                  <span>{isoDay(job.finished_at ?? job.created_at)}</span>
                </span>
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

function Apps({ apps }: { apps: readonly AppCard[] }) {
  return (
    <ul className={styles.cards}>
      {apps.map((app) => {
        const name = app.latest?.app_name ?? app.identifier;
        return (
          <li key={app.id}>
            <Link className={styles.card} href={`/apps/${app.id}`}>
              <span className={styles.thumb} aria-hidden="true">
                <OrbitMap items={(app.latest?.categories ?? []).map((category) => ({ category }))} initial={initialOf(name)} label="" whole />
              </span>
              <span className={styles.cardBody}>
                <span className={styles.cardHead}>
                  <span className={styles.cardName}>{name}</span>
                  <span className={styles.platformTag}>{platformOf(app.latest?.kind ?? (app.platform === "ios" ? "ipa" : "apk"))}</span>
                </span>
                <span className={styles.appIdentifier}>{app.identifier}</span>
                <span className={styles.appFacts}>
                  <span className={`${styles.badge} ${app.verified ? styles.badgeVerified : ""}`}>{app.verified ? "签名已验证" : "未验证"}</span>
                  <span>
                    {app.versions} 次公开分析{app.latest?.version ? ` · 最新 ${app.latest.version}` : ""}
                  </span>
                </span>
                <span className={styles.appNote}>
                  {app.verified ? `证书指纹 ${shortFingerprint(app.signer)}` : "未验证签名，不与其它上传合并"}
                </span>
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

export default async function MapsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const search = readMapSearch(await searchParams);
  const byApp = search.by === "app";
  const [listed, facets, grouped] = await Promise.all([
    byApp ? Promise.resolve({ jobs: [] as Listing[], next: "", failed: false }) : searchPublic(apiQuery(search, pageSize)),
    byApp ? Promise.resolve(undefined) : loadFacets(facetQuery(search)),
    byApp ? loadApps(appsQuery(search, pageSize)) : Promise.resolve({ apps: [] as AppCard[], failed: false }),
  ]);
  const failed = byApp ? grouped.failed : listed.failed;
  const count = byApp ? grouped.apps.length : listed.jobs.length;
  const filtered = isFiltered(search);
  const analyses = grouped.apps.reduce((sum, app) => sum + app.versions, 0);
  const resultLine = failed
    ? ""
    : byApp
      ? count === pageSize
        ? `最近 ${count} 个应用（更早请搜索）`
        : `${count} 个应用 · ${analyses} 次公开分析 · 按最新分析排序`
      : facets
        ? `共 ${facets.total} 次公开分析 · 按完成时间倒序`
        : "";
  const pastTheEnd = !byApp && !failed && count === 0 && search.after !== "";
  return (
    <div className={styles.page}>
      <Header>
        <SiteNav current="maps" />
      </Header>
      <main className={styles.main}>
        <section className={styles.intro}>
          <span className={styles.eyebrow}>公开广场</span>
          <h1 className={styles.title}>公开地图</h1>
          <p className={styles.lede}>看看别人公开的应用地图：它怎么搭起来、连向哪里、要了哪些权限。</p>
          <form className={styles.search} action="/maps" method="get" role="search">
            {byApp ? <input type="hidden" name="by" value="app" /> : null}
            {search.platform ? <input type="hidden" name="platform" value={search.platform} /> : null}
            {!byApp && search.has.length > 0 ? <input type="hidden" name="has" value={search.has.join(",")} /> : null}
            <label className={styles.field}>
              <svg aria-hidden="true" className={styles.fieldIcon} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                <circle cx="11" cy="11" r="7" />
                <path d="M20 20l-3.5-3.5" />
              </svg>
              <span className={styles.fieldLabel}>{byApp ? "包名或 bundle id" : "应用名或包名"}</span>
              <input type="search" name="q" defaultValue={search.q} maxLength={maxSearchLength} placeholder={byApp ? "包名或 bundle id，例如 org.example" : "应用名或包名，例如 level"} autoComplete="off" />
            </label>
            {byApp ? null : (
              <label className={`${styles.field} ${styles.fieldOrigin}`}>
                <span className={styles.fieldLabel}>代码位置（类、文件、检查项）</span>
                <input type="search" name="origin" defaultValue={search.origin} maxLength={maxSearchLength} placeholder="代码位置，例如 OkHttpClient" autoComplete="off" spellCheck={false} />
              </label>
            )}
            <button type="submit" className={styles.submit}>
              搜索
            </button>
          </form>
        </section>

        <div className={styles.toolbar}>
          <span className={styles.resultLine} role="status">
            {resultLine}
          </span>
          <div className={styles.toolbarEnd}>
            {filtered ? (
              <Link className={styles.clear} href={mapsLink({ ...search, q: "", origin: "", platform: "", has: [] })}>
                清除条件
              </Link>
            ) : null}
            <nav className={styles.views} aria-label="聚合方式">
              <Link className={styles.view} href={mapsLink(search, { by: "job" })} aria-current={byApp ? undefined : "page"}>
                按分析
              </Link>
              <Link className={styles.view} href={mapsLink(search, { by: "app", platform: appPlatforms.includes(search.platform) ? search.platform : "" })} aria-current={byApp ? "page" : undefined}>
                按应用
              </Link>
            </nav>
          </div>
        </div>

        <div className={styles.body}>
          <Filters search={search} facets={facets} />
          <section className={styles.results} aria-label="结果">
            {failed ? <p className={styles.empty}>暂无法获取公开地图，请稍后重试。</p> : null}
            {pastTheEnd ? (
              <div className={styles.emptyCard}>
                <span className={styles.emptyTitle}>已到最后一页</span>
                <Link className={styles.clear} href={pageLink(search, "")}>
                  回到最新
                </Link>
              </div>
            ) : null}
            {!failed && count === 0 && !pastTheEnd ? (
              <div className={styles.emptyCard}>
                <span className={styles.emptyTitle}>{filtered ? "无匹配的公开地图" : byApp ? "暂无带应用身份的公开地图" : "暂无公开地图"}</span>
                <span className={styles.emptyText}>
                  {filtered ? "换个关键词，或减少筛选条件再试。" : "分析完成后，在报告页切换为「公开」即可展示在这里。"}
                </span>
                {filtered ? (
                  <Link className={styles.clear} href={mapsLink({ ...search, q: "", origin: "", platform: "", has: [] })}>
                    清除条件
                  </Link>
                ) : (
                  <Link className={styles.cta} href="/#upload">
                    分析一个应用
                  </Link>
                )}
              </div>
            ) : null}
            {!byApp && count > 0 ? <Cards jobs={listed.jobs} /> : null}
            {byApp && count > 0 ? <Apps apps={grouped.apps} /> : null}
            {byApp ? null : (
              <div className={styles.pager}>
                {search.after && !pastTheEnd ? (
                  <Link className={styles.clear} href={pageLink(search, "")}>
                    回到最新
                  </Link>
                ) : null}
                {listed.next ? (
                  <Link className={styles.clear} href={pageLink(search, listed.next)}>
                    更早的 →
                  </Link>
                ) : null}
              </div>
            )}
          </section>
        </div>
      </main>
      <SiteFooter />
    </div>
  );
}
