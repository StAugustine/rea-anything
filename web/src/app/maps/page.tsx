import type { Metadata } from "next";
import Link from "next/link";
import { OrbitMap } from "@/components/OrbitMap";
import { Header, SiteNav, siteStyles } from "@/components/Site";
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
      <span className={styles.facetName}>
        <span className={`${styles.box} ${on ? styles.boxOn : ""}`} aria-hidden="true" />
        {name}
      </span>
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
        <p className={styles.facetNote}>按应用目前只有带应用身份的 Android 与 iOS 安装包。按发现和可信度筛选，在「按每次分析」里。</p>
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
      {byApp ? null : <p className={styles.facetNote}>「有某类发现」说的是这次分析读到了；没有读到不等于应用里没有。</p>}
    </aside>
  );
}

function Rows({ jobs }: { jobs: readonly Listing[] }) {
  return (
    <table className={styles.table}>
      <thead>
        <tr>
          <th scope="col">应用 · 版本</th>
          <th scope="col">平台</th>
          <th scope="col" className={styles.number}>
            发现
          </th>
          <th scope="col" className={styles.number}>
            代码位置
          </th>
          <th scope="col">分析完成于</th>
        </tr>
      </thead>
      <tbody>
        {jobs.map((job) => (
          <tr key={job.id}>
            <th scope="row">
              <Link className={styles.rowLink} href={`/jobs/${job.id}/report`}>
                <span className={styles.rowName}>{job.app_name ?? "未命名应用"}</span>
                {job.version ? <span className={styles.rowVersion}>{job.version}</span> : null}
              </Link>
              {job.headline ? <span className={styles.rowLine}>{job.headline}</span> : null}
            </th>
            <td className={styles.platform}>
              <span className={styles.cellLabel}>平台 </span>
              {platformOf(job.kind)}
            </td>
            <td className={styles.number}>
              <span className={styles.cellLabel}>发现 </span>
              {job.categories.length}
              {job.inferred ? <span className={styles.rowNote}> · {job.inferred} 条推断</span> : null}
            </td>
            <td className={styles.number}>
              <span className={styles.cellLabel}>代码位置 </span>
              {job.origins ?? 0}
            </td>
            <td className={styles.date}>
              <span className={styles.cellLabel}>分析完成于 </span>
              {isoDay(job.finished_at ?? job.created_at)}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function Apps({ apps }: { apps: readonly AppCard[] }) {
  return (
    <ul className={styles.apps}>
      {apps.map((app) => {
        const name = app.latest?.app_name ?? app.identifier;
        return (
          <li key={app.id}>
            <Link className={styles.app} href={app.latest ? `/jobs/${app.latest.id}/report` : "/maps"}>
              <span className={styles.thumb} aria-hidden="true">
                <OrbitMap items={(app.latest?.categories ?? []).map((category) => ({ category }))} initial={initialOf(name)} label="" whole />
              </span>
              <span className={styles.appBody}>
                <span className={styles.appName}>{name}</span>
                <span className={styles.appIdentifier}>{app.identifier}</span>
                <span className={styles.appFacts}>
                  <span className={`${styles.badge} ${app.verified ? styles.badgeVerified : ""}`}>{app.verified ? "签名密钥已验证" : "未验证"}</span>
                  <span>
                    {platformOf(app.latest?.kind ?? (app.platform === "ios" ? "ipa" : "apk"))} · {app.versions} 次公开的分析{app.latest?.version ? ` · 最新的是 ${app.latest.version}` : ""}
                  </span>
                </span>
                <span className={styles.appNote}>
                  {app.verified ? `签名已验证，密钥的证书指纹 ${shortFingerprint(app.signer)}。包名相同、指纹不同的，是另一把密钥签的。` : "标识是文件自己写的，签名没有验证，所以不和别的上传归在一起。"}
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
        ? `最新的 ${count} 个应用；更早的用搜索找`
        : `${count} 个应用 · ${analyses} 次公开的分析`
      : facets
        ? `${facets.total} 次公开的分析`
        : "";
  const pastTheEnd = !byApp && !failed && count === 0 && search.after !== "";
  return (
    <div className={styles.page}>
      <Header>
        <SiteNav current="maps" />
      </Header>
      <main className={styles.main}>
        <div className={styles.head}>
          <div className={styles.headText}>
            <h1 className={styles.title}>公开地图</h1>
            <span className={styles.resultLine} role="status">
              {resultLine}
            </span>
          </div>
          <nav className={styles.views} aria-label="聚合方式">
            <Link className={styles.view} href={mapsLink(search, { by: "job" })} aria-current={byApp ? undefined : "page"}>
              按每次分析
            </Link>
            <Link className={styles.view} href={mapsLink(search, { by: "app", platform: appPlatforms.includes(search.platform) ? search.platform : "" })} aria-current={byApp ? "page" : undefined}>
              按应用
            </Link>
          </nav>
        </div>

        <form className={styles.search} action="/maps" method="get" role="search">
          {byApp ? <input type="hidden" name="by" value="app" /> : null}
          {search.platform ? <input type="hidden" name="platform" value={search.platform} /> : null}
          {!byApp && search.has.length > 0 ? <input type="hidden" name="has" value={search.has.join(",")} /> : null}
          <label className={styles.field}>
            <span className={styles.fieldLabel}>{byApp ? "包名或 bundle id" : "应用名或包名"}</span>
            <input type="search" name="q" defaultValue={search.q} maxLength={maxSearchLength} placeholder={byApp ? "例如 org.example" : "例如 level 或 org.example"} autoComplete="off" />
          </label>
          {byApp ? null : (
            <label className={styles.field}>
              <span className={styles.fieldLabel}>代码位置（类、文件、检查项）</span>
              <input type="search" name="origin" defaultValue={search.origin} maxLength={maxSearchLength} placeholder="例如 OkHttpClient 或 AndroidManifest.xml" autoComplete="off" spellCheck={false} />
            </label>
          )}
          <button type="submit" className={siteStyles.buttonDark}>
            搜索
          </button>
          {filtered ? (
            <Link className={styles.clear} href={mapsLink({ ...search, q: "", origin: "", platform: "", has: [] })}>
              清除条件
            </Link>
          ) : null}
        </form>

        <div className={styles.body}>
          <Filters search={search} facets={facets} />
          <section className={styles.results} aria-label="结果">
            {failed ? <p className={styles.empty}>暂时取不到公开地图，请稍后再试。</p> : null}
            {pastTheEnd ? (
              <div className={styles.emptyCard}>
                <span className={styles.emptyTitle}>这一页之后没有了</span>
                <Link className={styles.clear} href={pageLink(search, "")}>
                  回到最新
                </Link>
              </div>
            ) : null}
            {!failed && count === 0 && !pastTheEnd ? (
              <div className={styles.emptyCard}>
                <span className={styles.emptyTitle}>{filtered ? "没有符合条件的公开地图" : byApp ? "还没有带应用身份的公开地图" : "还没有人公开地图"}</span>
                <span className={styles.emptyText}>
                  {filtered ? "换一个词，或者去掉几个条件看看。" : "分析完成后，在报告页把「仅自己」切到「公开」，它就会出现在这里。"}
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
            {!byApp && count > 0 ? (
              <div className={styles.tableBox}>
                <Rows jobs={listed.jobs} />
              </div>
            ) : null}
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
