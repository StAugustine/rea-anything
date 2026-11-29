import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import { pickReleases, releaseLabel } from "@/lib/app-view";
import { compareReleases, sameFile, type Comparison } from "@/lib/compare";
import { categoryName, initialOf, platformOf } from "@/lib/format";
import { isoDay } from "@/lib/report-gaps";
import { loadApp, loadJob } from "@/lib/server-api";
import type { AppDetail, AppSummary, Finding } from "@/lib/types";
import styles from "./app.module.css";

export const dynamic = "force-dynamic";

const idPattern = /^[0-9a-f]{32}$/;

interface Props {
  params: Promise<{ id: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

function nameOf(app: AppDetail): string {
  return app.releases.find((release) => release.app_name)?.app_name ?? app.identifier;
}

function platformName(platform: string): string {
  return platformOf(platform === "ios" ? "ipa" : "apk");
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { id } = await params;
  const app = await loadApp(id);
  return app ? { title: `${nameOf(app)} · 各个版本` } : { title: "应用", robots: { index: false } };
}

function Basis({ app }: { app: AppSummary }) {
  if (!app.verified) {
    return (
      <section className={styles.basis} aria-label="归为同一个应用的依据">
        <h2 className={styles.eyebrow}>归为同一个应用的依据</h2>
        <p className={styles.basisLead}>没有依据，所以这里只有这一次上传。</p>
        <ul className={styles.basisList}>
          <li>
            <span className={`${styles.badge}`}>未验证</span>
            {app.platform === "ios" ? "bundle id" : "包名"} <code>{app.identifier}</code> 是文件自己写的，谁都可以写成这样。
          </li>
          {app.team ? (
            <li>
              文件里写的团队标识是 <code>{app.team}</code>，同样没有验证。
            </li>
          ) : null}
          <li>{app.platform === "ios" ? "这里不验证 iOS 的代码签名。" : "这个文件的签名没有验证通过，或者没有可以验证的签名。"}所以它不和任何别的上传归在一起。</li>
        </ul>
      </section>
    );
  }
  return (
    <section className={styles.basis} aria-label="归为同一个应用的依据">
      <h2 className={styles.eyebrow}>归为同一个应用的依据</h2>
      <ul className={styles.basisList}>
        <li>
          <span className={`${styles.badge} ${styles.badgeVerified}`}>包名</span>
          <code>{app.identifier}</code>
        </li>
        <li>
          <span className={`${styles.badge} ${styles.badgeVerified}`}>签名密钥，已验证</span>
          证书指纹（SHA-256）<code className={styles.fingerprint}>{app.signer}</code>
        </li>
      </ul>
      <p className={styles.basisNote}>
        包名相同、并且由这把签名密钥签出的文件，才归到这一页。验证通过说明的是：文件是用这把密钥签的，签名覆盖的内容没有被改过；它不说明签名的人是谁，证书里的名字是签的人自己填的。
      </p>
    </section>
  );
}

function Items({ sign, tone, items }: { sign: string; tone: "added" | "removed"; items: readonly Finding[] }) {
  return (
    <>
      {items.map((item) => (
        <li key={`${tone}-${item.seq}`} className={`${styles.change} ${styles[tone]}`}>
          <span className={styles.changeSign} aria-hidden="true">
            {sign}
          </span>
          <span className={styles.changeBody}>
            <span className={styles.changeLabel}>
              <span className={styles.visuallyHidden}>{tone === "added" ? "新增：" : "移除："}</span>
              {item.label}
              <span className={styles.changeKind}>{categoryName(item.category)}</span>
            </span>
            <span className={styles.changeText}>{item.summary}</span>
          </span>
        </li>
      ))}
    </>
  );
}

function Changes({ result, olderLabel, newerLabel, sameVersion }: { result: Comparison; olderLabel: string; newerLabel: string; sameVersion: boolean }) {
  const permission = result.changes.find((change) => change.category === "permission");
  const permissionLine =
    permission === undefined || permission.added.length + permission.removed.length === 0
      ? "权限类的发现没有变化"
      : `权限类的发现有变化：新增 ${permission.added.length} 条，移除 ${permission.removed.length} 条`;
  const kept = result.changes.flatMap((change) => change.kept);
  return (
    <section className={styles.compare} aria-label="两个版本的对比">
      <h2 className={styles.compareTitle}>
        {olderLabel} → {newerLabel} 变了什么
      </h2>
      {sameVersion || sameFile(result) ? (
        <p className={styles.caution}>
          {sameFile(result) ? "这两次分析的是同一个文件" : "这两次分析的是同一个版本号"}，下面的差别来自分析本身，不是应用的变化。
        </p>
      ) : null}
      <div className={styles.chips}>
        <span className={`${styles.chip} ${result.added > 0 ? styles.chipAdded : ""}`}>+{result.added} 新增</span>
        <span className={`${styles.chip} ${result.removed > 0 ? styles.chipRemoved : ""}`}>−{result.removed} 移除</span>
        <span className={styles.chip}>{permissionLine}</span>
      </div>
      {result.added + result.removed === 0 ? <p className={styles.note}>两次分析的发现一一对得上，没有新增也没有移除。</p> : null}
      <ul className={styles.changes}>
        <Items sign="+" tone="added" items={result.changes.flatMap((change) => change.added)} />
        <Items sign="−" tone="removed" items={result.changes.flatMap((change) => change.removed)} />
      </ul>
      {kept.length > 0 ? (
        <details className={styles.kept}>
          <summary>另外 {kept.length} 个发现两个版本都有，收起了</summary>
          <ul className={styles.keptList}>
            {kept.map((item) => (
              <li key={item.seq}>
                {item.label}
                <span className={styles.changeKind}>{categoryName(item.category)}</span>
              </li>
            ))}
          </ul>
        </details>
      ) : null}
      <p className={styles.note}>
        对比按类别和发现的标题来配对。标题是每次分析时现写的，同一件事两次的写法可能不同，那样会被算成一条移除、一条新增；请把这里当成线索，回到两份报告里核对。
      </p>
    </section>
  );
}

export default async function AppPage({ params, searchParams }: Props) {
  const { id } = await params;
  if (!idPattern.test(id)) notFound();
  const app = await loadApp(id);
  if (!app || app.releases.length === 0) notFound();
  const query = await searchParams;
  const pick = (key: string): string => (typeof query[key] === "string" && idPattern.test(query[key]) ? query[key] : "");
  const picked = pickReleases(app.releases, pick("v"), pick("vs"));
  if (!picked) notFound();
  const { ordered, selected, against, older, newer } = picked;
  const [olderJob, newerJob] = await Promise.all([older ? loadJob(older.id, false) : Promise.resolve(undefined), newer ? loadJob(newer.id, false) : Promise.resolve(undefined)]);
  const result = olderJob && newerJob ? compareReleases(olderJob, newerJob) : undefined;
  const name = nameOf(app);
  const link = (v: string, vs?: string): string => `/apps/${app.id}?v=${v}${vs ? `&vs=${vs}` : ""}`;
  return (
    <div className={styles.page}>
      <Header>
        <SiteNav current="maps" />
      </Header>
      <main className={styles.main}>
        <nav className={styles.crumbs} aria-label="位置">
          <Link href="/maps?by=app">公开地图</Link>
          <span aria-hidden="true">/</span>
          <span aria-current="page">{name}</span>
        </nav>

        <header className={styles.head}>
          <span className={styles.icon} aria-hidden="true">
            {initialOf(name)}
          </span>
          <div className={styles.headText}>
            <h1 className={styles.title}>{name}</h1>
            <span className={styles.identifier}>{app.identifier}</span>
          </div>
          {app.verified ? (
            <Link className={styles.upload} href="/#upload">
              上传另一个版本
            </Link>
          ) : null}
        </header>

        <Basis app={app} />

        <div className={styles.platforms}>
          <span className={styles.platform}>
            {platformName(app.platform)}
            <span className={styles.platformCount}>{app.releases.length} 次公开的分析</span>
          </span>
        </div>

        <div className={styles.body}>
          <section className={styles.releases} aria-label="版本">
            <h2 className={styles.eyebrow}>版本 · 新到旧（按构建号）</h2>
            <ol className={styles.releaseList}>
              {ordered.map((release, index) => (
                <li key={release.id}>
                  <Link className={styles.release} href={link(release.id)} aria-current={release.id === selected.id ? "true" : undefined}>
                    <span className={styles.releaseHead}>
                      <span className={styles.releaseName}>{releaseLabel(release, ordered)}</span>
                      {release.build ? <span className={styles.releaseCode}>构建号 {release.build}</span> : null}
                      {index === 0 && ordered.length > 1 ? <span className={styles.tag}>构建号最大</span> : null}
                    </span>
                    <span className={styles.releaseMeta}>
                      {isoDay(release.finished_at ?? release.created_at)} 分析 · {release.categories.length} 个发现
                    </span>
                  </Link>
                </li>
              ))}
            </ol>
            <p className={styles.note}>
              {app.verified ? "缺一个版本？上传同一个包名、同一把密钥签的其他版本，公开后会自动并到这里。" : "没有验证的上传不会和别的版本并到一起，所以这里只会有这一条。"}
            </p>
          </section>

          <div className={styles.detail}>
            <section className={styles.summary} aria-label="选中的版本">
              <span className={styles.summaryMeta}>
                {releaseLabel(selected, ordered)} · {isoDay(selected.finished_at ?? selected.created_at)} · {selected.categories.length} 个发现
                {selected.inferred ? `，其中 ${selected.inferred} 条是推断` : ""}
              </span>
              <p className={styles.summaryLine}>{selected.headline ?? "这次分析没有写一句话结论。"}</p>
              <div className={styles.actions}>
                <Link className={styles.primary} href={`/jobs/${selected.id}/report`}>
                  打开报告
                </Link>
                {ordered
                  .filter((release) => release.id !== selected.id)
                  .map((release) => (
                    <Link key={release.id} className={`${styles.secondary} ${against?.id === release.id ? styles.secondaryOn : ""}`} href={link(selected.id, release.id)}>
                      {against?.id === release.id ? "正在和 " : "和 "}
                      {releaseLabel(release, ordered)} 对比
                    </Link>
                  ))}
              </div>
            </section>

            {result && older && newer ? (
              <Changes result={result} olderLabel={releaseLabel(older, ordered)} newerLabel={releaseLabel(newer, ordered)} sameVersion={picked.sameVersion} />
            ) : app.releases.length > 1 ? (
              <p className={styles.note}>没能取到两个版本的发现，暂时不能对比。</p>
            ) : (
              <p className={styles.note}>只有一次公开的分析，没有可以对比的。</p>
            )}
          </div>
        </div>

        {app.others.length > 0 ? (
          <section className={styles.others} aria-label="标识相同但不是同一个应用">
            <h2 className={styles.eyebrow}>标识相同，但不归在一起的</h2>
            <p className={styles.note}>它们写着同样的{app.platform === "ios" ? " bundle id" : "包名"}，但不是同一把已验证的密钥签的，所以各自单列。</p>
            <ul className={styles.otherList}>
              {app.others.map((other) => (
                <li key={other.id}>
                  <Link className={styles.other} href={`/apps/${other.id}`}>
                    <span className={`${styles.badge} ${other.verified ? styles.badgeVerified : ""}`}>{other.verified ? (app.verified ? "另一把已验证的密钥" : "已验证的密钥") : "未验证"}</span>
                    {other.verified && other.signer ? <code>{`${other.signer.slice(0, 8)}…${other.signer.slice(-8)}`}</code> : null}
                    <span className={styles.otherMeta}>
                      {other.versions} 次公开的分析 · 最近 {isoDay(other.latest_at)}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ) : null}
      </main>
      <SiteFooter />
    </div>
  );
}
