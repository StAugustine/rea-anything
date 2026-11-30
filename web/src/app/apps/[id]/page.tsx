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
      <section className={styles.basis} aria-label="应用归属依据">
        <h2 className={styles.eyebrow}>应用归属依据</h2>
        <p className={styles.basisLead}>暂无归属依据，仅展示本次上传。</p>
        <ul className={styles.basisList}>
          <li>
            <span className={`${styles.badge}`}>未验证</span>
            {app.platform === "ios" ? "Bundle ID" : "包名"} <code>{app.identifier}</code> 为文件自声明，未经校验。
          </li>
          {app.team ? (
            <li>
              自声明团队标识 <code>{app.team}</code>，同样未经校验。
            </li>
          ) : null}
          <li>{app.platform === "ios" ? "暂不支持校验 iOS 代码签名。" : "该文件未通过签名校验或无有效签名。"}因此不与其它上传合并。</li>
        </ul>
      </section>
    );
  }
  return (
    <section className={styles.basis} aria-label="应用归属依据">
      <h2 className={styles.eyebrow}>应用归属依据</h2>
      <ul className={styles.basisList}>
        <li>
          <span className={`${styles.badge} ${styles.badgeVerified}`}>包名</span>
          <code>{app.identifier}</code>
        </li>
        <li>
          <span className={`${styles.badge} ${styles.badgeVerified}`}>签名已验证</span>
          证书指纹（SHA-256）<code className={styles.fingerprint}>{app.signer}</code>
        </li>
      </ul>
      <p className={styles.basisNote}>
        仅合并同包名且同签名指纹的文件。验证通过仅代表签名完整未被篡改，不代表开发者真实身份。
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
      ? "权限无变化"
      : `权限变化：+${permission.added.length} / −${permission.removed.length}`;
  const kept = result.changes.flatMap((change) => change.kept);
  return (
    <section className={styles.compare} aria-label="版本对比">
      <h2 className={styles.compareTitle}>
        {olderLabel} → {newerLabel} 变化
      </h2>
      {sameVersion || sameFile(result) ? (
        <p className={styles.caution}>
          {sameFile(result) ? "两次分析为同一文件" : "两次分析为同一版本号"}，以下差异来自模型分析本身，而非应用变更。
        </p>
      ) : null}
      <div className={styles.chips}>
        <span className={`${styles.chip} ${result.added > 0 ? styles.chipAdded : ""}`}>+{result.added} 新增</span>
        <span className={`${styles.chip} ${result.removed > 0 ? styles.chipRemoved : ""}`}>−{result.removed} 移除</span>
        <span className={styles.chip}>{permissionLine}</span>
      </div>
      {result.added + result.removed === 0 ? <p className={styles.note}>两次分析的发现完全一致，无增减。</p> : null}
      <ul className={styles.changes}>
        <Items sign="+" tone="added" items={result.changes.flatMap((change) => change.added)} />
        <Items sign="−" tone="removed" items={result.changes.flatMap((change) => change.removed)} />
      </ul>
      {kept.length > 0 ? (
        <details className={styles.kept}>
          <summary>其余 {kept.length} 项无变化（已折叠）</summary>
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
        对比基于类别与标题匹配。由于标题由模型实时生成，同一项的表述差异可能导致误判为增删，请以原报告为准。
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
              {app.verified ? "上传同包名且同签名密钥的其它版本，完成后将自动归并至此。" : "未验证签名的上传不与其它版本合并。"}
            </p>
          </section>

          <div className={styles.detail}>
            <section className={styles.summary} aria-label="选中的版本">
              <span className={styles.summaryMeta}>
                {releaseLabel(selected, ordered)} · {isoDay(selected.finished_at ?? selected.created_at)} · {selected.categories.length} 个发现
                {selected.inferred ? `（含 ${selected.inferred} 条推断）` : ""}
              </span>
              <p className={styles.summaryLine}>{selected.headline ?? "本次分析未生成一句话概览。"}</p>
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
              <p className={styles.note}>未能获取两个版本的发现数据，暂无法对比。</p>
            ) : (
              <p className={styles.note}>仅有一次公开分析，暂无可对比版本。</p>
            )}
          </div>
        </div>

        {app.others.length > 0 ? (
          <section className={styles.others} aria-label="同标识但不同签名">
            <h2 className={styles.eyebrow}>同标识 · 不同签名</h2>
            <p className={styles.note}>以下应用虽声明了相同的{app.platform === "ios" ? " Bundle ID" : "包名"}，但签名密钥不同或未验证，故单独列出。</p>
            <ul className={styles.otherList}>
              {app.others.map((other) => (
                <li key={other.id}>
                  <Link className={styles.other} href={`/apps/${other.id}`}>
                    <span className={`${styles.badge} ${other.verified ? styles.badgeVerified : ""}`}>{other.verified ? (app.verified ? "另一已验证密钥" : "已验证密钥") : "未验证"}</span>
                    {other.verified && other.signer ? <code>{`${other.signer.slice(0, 8)}…${other.signer.slice(-8)}`}</code> : null}
                    <span className={styles.otherMeta}>
                      {other.versions} 次公开分析 · 最近 {isoDay(other.latest_at)}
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
